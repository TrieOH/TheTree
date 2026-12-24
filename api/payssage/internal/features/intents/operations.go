package intents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"payssage/errs"
	"payssage/internal/apps"
	"payssage/internal/audit"
	"payssage/internal/authz"
	"payssage/internal/events"
	"payssage/internal/seal"
	"payssage/models"
	"payssage/ports"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

type Deps struct {
	Intents  ports.IntentRepo
	Refunds  ports.RefundRepo
	Groups   ports.GroupRepo
	Wallets  ports.WalletRepo
	Sellers  ports.SellerRepo
	Authz    *authz.Service
	Audit    *audit.Log
	Apps     *apps.Apps
	TestMode bool
	// UniventsWalletID gets the events Univents knows, until its rework.
	UniventsWalletID uuid.UUID
	Tx               database.TxRunner
	Events           *events.Emitter
	Vault            *seal.Vault
	Jobs             libjobs.DelayedEnqueuer
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) CancelIntent(ctx context.Context, intentID uuid.UUID) (*models.Intent, error) {
	intent, err := o.Intents.GetByID(ctx, intentID)
	if err != nil {
		return nil, err
	}
	err = o.Authz.Payments(ctx, intent.WalletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}

	return o.cancel(ctx, intent)
}

func (o *Operations) cancel(ctx context.Context, intent *models.Intent) (*models.Intent, error) {
	if !intent.Status.Open() {
		return nil, &errs.IntentStatusError{Action: "cancelled", IntentStatus: string(intent.Status)}
	}

	provider, err := o.provider(ctx, intent)
	if err != nil {
		return nil, err
	}

	event := audit.Event{Action: models.AuditPaymentCancelled, WalletID: &intent.WalletID, Target: &intent.ID}
	if intent.TransactionID() == "" {
		// The checkout's answer was lost, so the payment is looked for first.
		_ = provider.Refresh(ctx, intent)
	}
	err = provider.CancelPendingPayment(ctx, intent)
	if err != nil {
		err = o.afterFailure(ctx, intent, err, func(i *models.Intent) bool { return i.Status == models.IntentStatusCancelled })
	}
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "error cancelling payment",
			slog.String("provider", intent.Provider),
			slog.String("intent_id", intent.ID.String()),
			telemetry.Err(err),
		)
		o.Audit.FailedIf(ctx, err, event)
		return nil, err
	}

	settled, err := o.Settle(ctx, intent, nil)
	if err == nil {
		o.Audit.Observe(ctx, event)
	}
	return settled, err
}

// provider is the app the payment was made through, whatever the wallet uses
// now.
func (o *Operations) provider(ctx context.Context, intent *models.Intent) (ports.PaymentAbstractionLayer, error) { //nolint:ireturn // the registry's
	app, err := o.Apps.ForPayment(ctx, intent)
	if err != nil {
		return nil, err
	}
	return o.Apps.Provider(app)
}

func (o *Operations) Checkout(ctx context.Context, req models.CheckoutRequest) (*models.Intent, error) {
	charge, err := chargeOf(req)
	if err != nil {
		return nil, err
	}
	var metadata json.RawMessage
	if req.Metadata != nil {
		metadata, err = json.Marshal(req.Metadata)
		if err != nil {
			return nil, errs.ErrInvalidMetadata
		}
	}
	return o.checkout(ctx, models.CreateIntentInput{
		WalletID:    req.WalletID,
		SellerID:    req.SellerID,
		Currency:    req.Currency,
		AmountCents: req.AmountCents,
		Charge:      charge,
		Metadata:    &metadata,
		ExpiresAt:   req.ExpiresAt,
		Donation:    req.Donation != nil && *req.Donation,
		ExternalID:  req.ExternalID,
		Group:       groupOf(req.Group, req.ExternalGroup),
	})
}

// groupOf is the group a payment names. external_group is how Univents does it.
func groupOf(group *models.GroupRef, externalGroup *string) *models.GroupRef {
	if group == nil && externalGroup != nil && *externalGroup != "" {
		return &models.GroupRef{ID: *externalGroup}
	}
	return group
}

func (o *Operations) checkout(ctx context.Context, payload models.CreateIntentInput) (*models.Intent, error) {
	wallet, err := o.Wallets.GetByID(ctx, payload.WalletID)
	if err != nil {
		return nil, err
	}
	err = o.Authz.Payments(ctx, wallet.ID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}

	app, own, err := o.Apps.ForWallet(ctx, wallet)
	if err != nil {
		return nil, err
	}
	feeBps := wallet.FeeBps
	if payload.Donation {
		if !wallet.DonationsAllowed {
			return nil, errs.ErrDonationsOff
		}
		feeBps = 0
	}
	if !own && feeBps > 0 {
		return nil, errs.ErrFeeNeedsCollector
	}
	seller, err := o.Sellers.GetByID(ctx, payload.SellerID, app.AppKey)
	if err != nil {
		return nil, err
	}
	if seller.WalletID != wallet.ID {
		return nil, errs.ErrSellerNotInWallet
	}
	if !seller.Connected {
		// Never through another app or the other side: that would charge for
		// real in sandbox, or pay the cut to someone else.
		return nil, &errs.SellerNotConnectedError{SellerID: seller.ID, Sandbox: wallet.Sandbox}
	}
	if !seller.Takes(payload.Charge.Method) {
		return nil, &errs.MethodNotAvailableError{SellerID: seller.ID, Method: string(payload.Charge.Method)}
	}
	provider, err := o.Apps.Provider(app)
	if err != nil {
		return nil, err
	}

	expiresAt, err := deadline(wallet, payload)
	if err != nil {
		return nil, err
	}

	intent, reused, err := o.openIntent(ctx, wallet, payload.Group, models.Intent{
		ID:           uuid.NewV7(),
		WalletID:     wallet.ID,
		SellerID:     seller.ID,
		CollectorID:  app.CollectorID,
		AmountCents:  payload.AmountCents,
		Currency:     payload.Currency,
		Sandbox:      wallet.Sandbox,
		Provider:     seller.Provider,
		Status:       models.IntentStatusPending,
		ProviderData: json.RawMessage(`{}`), // the column is NOT NULL
		Metadata:     payload.Metadata,
		ExternalID:   payload.ExternalID,
		Donation:     payload.Donation,
		FeeBps:       &feeBps,
		FeeCents:     feeCents(payload.AmountCents, feeBps),
		ExpiresAt:    expiresAt,
		Method:       &payload.Charge.Method,
	}, payload.Charge)
	if err != nil {
		return nil, err
	}
	if reused && (!awaitsProvider(intent) || intent.Expired(time.Now())) {
		return intent, nil
	}
	if !reused {
		// Before charging, so a lost answer is looked for even if Payssage
		// stops right here.
		o.checkLater(ctx, intent, nextCheck(intent))
	}

	charged, err := o.charge(ctx, provider, intent, payload.Charge, reused)
	o.auditCharge(ctx, intent, reused, err)
	return charged, err
}

func (o *Operations) auditCharge(ctx context.Context, intent *models.Intent, reused bool, err error) {
	event := audit.Event{
		Action: models.AuditPaymentCreated, WalletID: &intent.WalletID, Target: &intent.ID,
		After: audit.Fields{"amount_cents": intent.AmountCents, "sandbox": intent.Sandbox},
	}
	o.Audit.FailedIf(ctx, err, event)
	if err == nil && !reused {
		o.Audit.Observe(ctx, event)
	}
}

// charge makes the payment of a saved intent at the provider.
func (o *Operations) charge(ctx context.Context, provider ports.PaymentAbstractionLayer, intent *models.Intent, charge *models.Charge, reused bool) (*models.Intent, error) {
	err := provider.Checkout(ctx, intent, charge)
	if unknownOutcome(err) {
		err = o.afterFailure(ctx, intent, err, func(i *models.Intent) bool { return i.TransactionID() != "" })
	}
	if err != nil {
		// The earlier attempt of a reused intent may have charged, whatever
		// this one's answer, so that intent stays open.
		if !reused {
			o.failCheckout(ctx, intent, err)
		}
		return nil, err
	}

	updated, err := o.Intents.Update(ctx, *intent)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "checkout charged but intent update failed",
			slog.String("provider", intent.Provider),
			slog.String("intent_id", intent.ID.String()),
			telemetry.Err(err),
		)
		return nil, err
	}

	if !updated.Status.Open() {
		o.checkLater(ctx, updated, time.Now().Add(settledCheck))
	}
	return o.withItems(ctx, updated)
}

// feeCents is the wallet's cut of an amount, rounded to the nearest cent.
func feeCents(amountCents int64, feeBps int) int64 {
	return (amountCents*int64(feeBps) + 5000) / 10000
}

// itemsToKeep are the order's items. Univents sends them only for the fraud
// check, so ones that don't add up are left out instead of refused.
func itemsToKeep(charge *models.Charge, amountCents int64) []models.Item {
	if !models.AddUp(charge.Items, amountCents) {
		return nil
	}
	return charge.Items
}

// openIntent saves the intent to charge. It is saved before charging, so a
// charge never exists without its intent: the payment webhook finds it, and
// nothing is lost if the update after the charge fails.
//
// A caller that retries a checkout sends the same external id. When the
// wallet has an intent for it that is still open or paid, that one is
// returned (reused) instead of a second one, which would be charged again.
// After a failed, rejected, cancelled or refunded one the order can be paid
// again, always for the same seller and amount.
func (o *Operations) openIntent(ctx context.Context, wallet *models.Wallet, group *models.GroupRef, intent models.Intent, charge *models.Charge) (_ *models.Intent, reused bool, err error) {
	fingerprints := o.attemptFingerprints(&intent, charge)
	create := func(ctx context.Context) (*models.Intent, error) {
		err := o.checkCardLimit(ctx, wallet, fingerprints)
		if err != nil {
			return nil, err
		}
		if group != nil {
			err = o.Groups.Save(ctx, wallet.ID, *group)
			if err != nil {
				return nil, err
			}
			intent.GroupID = &group.ID
		}
		created, err := o.Intents.Create(ctx, intent)
		if err != nil {
			return nil, err
		}
		// Saving it waited for a deletion of the wallet to finish, if there
		// was one, so this sees it.
		deleted, err := o.Wallets.IsDeleted(ctx, wallet.ID)
		if err != nil {
			return nil, err
		}
		if deleted {
			return nil, errs.ErrWalletDeleted
		}
		err = o.Intents.SaveCardAttempt(ctx, created.ID, fingerprints)
		if err != nil {
			return nil, err
		}
		return created, o.Refunds.CreateItems(ctx, created.ID, itemsToKeep(charge, intent.AmountCents))
	}
	var opened *models.Intent
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if intent.ExternalID == nil || *intent.ExternalID == "" {
			opened, err = create(ctx)
			return err
		}
		err := o.Intents.LockExternalID(ctx, intent.WalletID, *intent.ExternalID)
		if err != nil {
			return err
		}
		opened, err = o.Intents.GetByExternalID(ctx, intent.WalletID, intent.Sandbox, *intent.ExternalID)
		switch {
		case errors.Is(err, database.ErrNotFound):
		case err != nil:
			return err
		case opened.SellerID != intent.SellerID || opened.AmountCents != intent.AmountCents || opened.Currency != intent.Currency || opened.Donation != intent.Donation:
			return &errs.ExternalIDInUseError{IntentID: opened.ID}
		case opened.Status.Open() || opened.Status == models.IntentStatusSucceeded:
			reused = true
			return nil
		}
		opened, err = create(ctx)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	return opened, reused, nil
}

// awaitsProvider reports whether a saved intent has no payment on record: its
// checkout is still running, or its answer was lost. Charging it again is
// safe, because the provider's idempotency key is the intent's id: a payment
// it already made is answered again, not made twice.
func awaitsProvider(intent *models.Intent) bool {
	return intent.Status == models.IntentStatusPending && intent.TransactionID() == ""
}

// failCheckout marks a saved intent failed when its checkout surely created
// no payment. When the outcome is unknown the intent stays pending: the
// provider may have charged, and the webhook, a retry or its check settles it.
func (o *Operations) failCheckout(ctx context.Context, intent *models.Intent, cause error) {
	if unknownOutcome(cause) {
		return
	}
	err := o.Intents.FailUncharged(context.WithoutCancel(ctx), intent.ID)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "error marking intent failed",
			slog.String("intent_id", intent.ID.String()),
			telemetry.Err(err),
		)
	}
}

func (o *Operations) GetIntent(ctx context.Context, intentID uuid.UUID) (*models.Intent, error) {
	intent, err := o.Intents.GetByID(ctx, intentID)
	if err != nil {
		return nil, err
	}
	err = o.Authz.Payments(ctx, intent.WalletID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}

	return o.withItems(ctx, intent)
}

func (o *Operations) withItems(ctx context.Context, intent *models.Intent) (*models.Intent, error) {
	items, err := o.Refunds.ListItems(ctx, intent.ID)
	if err != nil {
		return nil, err
	}
	intent.Items = items
	return intent, nil
}

func (o *Operations) HardCreateIntent(ctx context.Context, req models.HardCreateIntentRequest) (*models.Intent, error) {
	providerData, err := json.Marshal(req.ProviderData)
	if err != nil {
		return nil, errs.ErrInvalidProviderData
	}
	var metadata json.RawMessage
	if req.Metadata != nil {
		metadata, err = json.Marshal(req.Metadata)
		if err != nil {
			return nil, errs.ErrInvalidMetadata
		}
	}
	sandbox := false
	if req.Sandbox != nil {
		sandbox = *req.Sandbox
	}
	return o.HardCreate(ctx, models.HardCreateIntentInput{
		WalletID:      req.WalletID,
		SellerID:      req.SellerID,
		CollectorID:   req.CollectorID,
		AmountCents:   req.AmountCents,
		Currency:      req.Currency,
		Sandbox:       sandbox,
		Provider:      req.Provider,
		Status:        req.Status,
		ProviderData:  providerData,
		Metadata:      &metadata,
		ExternalID:    req.ExternalID,
		ExternalGroup: req.ExternalGroup,
	})
}

func (o *Operations) HardCreate(ctx context.Context, req models.HardCreateIntentInput) (*models.Intent, error) {
	if !o.TestMode {
		return nil, errs.ErrTestModeOnly
	}
	_, err := o.Authz.Wallet(ctx, req.WalletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}

	id := uuid.NewV7()

	intent := &models.Intent{
		ID:           id,
		WalletID:     req.WalletID,
		SellerID:     req.SellerID,
		CollectorID:  req.CollectorID,
		AmountCents:  req.AmountCents,
		Currency:     req.Currency,
		Sandbox:      req.Sandbox,
		Provider:     req.Provider,
		Status:       req.Status,
		ProviderData: req.ProviderData,
		Metadata:     req.Metadata,
		ExternalID:   req.ExternalID,
	}
	if group := groupOf(nil, req.ExternalGroup); group != nil {
		err = o.Groups.Save(ctx, req.WalletID, *group)
		if err != nil {
			return nil, err
		}
		intent.GroupID = &group.ID
	}

	return o.Intents.Create(ctx, *intent)
}

// ListIntentsByProfile lists the intents on an organization's wallets when
// organizationID is set, and otherwise the caller's own.
func (o *Operations) ListIntentsByProfile(ctx context.Context, organizationID *uuid.UUID) ([]models.Intent, error) {
	if organizationID != nil {
		_, err := o.Authz.Org(ctx, *organizationID, models.OrganizationRoleMember)
		if err != nil {
			return nil, err
		}
		return o.Intents.ListByOrg(ctx, *organizationID)
	}

	ident, err := o.Authz.Person(ctx)
	if err != nil {
		return nil, err
	}

	return o.Intents.ListByOwner(ctx, ident.Sub.ID)
}

func (o *Operations) ListWalletIntents(ctx context.Context, walletID uuid.UUID) ([]models.Intent, error) {
	_, err := o.Authz.Wallet(ctx, walletID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}

	return o.Intents.ListByWallet(ctx, walletID)
}

// TestmodeRefundIntent simulates a confirmed refund without contacting a
// provider, flipping a succeeded intent to refunded and writing a synthetic
// refund marker in provider_data.
func (o *Operations) TestmodeRefundIntent(ctx context.Context, intentID uuid.UUID) (*models.Intent, error) {
	if !o.TestMode {
		return nil, errs.ErrTestModeOnly
	}
	intent, err := o.Intents.GetByID(ctx, intentID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Wallet(ctx, intent.WalletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	if intent.Status == models.IntentStatusRefunded {
		return intent, nil
	}
	if intent.Status != models.IntentStatusSucceeded {
		return nil, &errs.IntentStatusError{Action: "refunded", IntentStatus: string(intent.Status)}
	}

	var pd models.MercadoPagoIntentData
	_ = json.Unmarshal(intent.ProviderData, &pd)
	fakeID := new("testmode-refund-" + intent.ID.String()[:8])
	pd.RefundID = fakeID
	status := new("approved")
	pd.RefundStatus = status
	pd.RefundAmountCents = &intent.AmountCents
	raw, err := json.Marshal(&pd)
	if err != nil {
		return nil, fmt.Errorf("marshal provider data: %w", err)
	}
	intent.ProviderData = raw
	intent.Status = models.IntentStatusRefunded

	return o.Intents.Update(ctx, *intent)
}
