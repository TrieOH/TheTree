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
	"payssage/internal/sqlc"
	"payssage/models"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

type Deps struct {
	DB       *sqlc.DB
	Authz    *authz.Service
	Audit    *audit.Log
	Apps     *apps.Apps
	TestMode bool
	Tx       database.TxRunner
	Events   *events.Emitter
	Vault    *seal.Vault
	Jobs     libjobs.DelayedEnqueuer
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) CancelIntent(ctx context.Context, intentID uuid.UUID) (*models.Intent, error) {
	intent, err := o.DB.GetIntentByID(ctx, intentID)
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
func (o *Operations) provider(ctx context.Context, intent *models.Intent) (apps.Provider, error) { //nolint:ireturn // the registry's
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
	metadata, err := metadataOf(req.Metadata)
	if err != nil {
		return nil, err
	}
	wallet, err := o.DB.GetWalletByID(ctx, req.WalletID)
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
	donation := req.Donation != nil && *req.Donation
	if donation {
		if !wallet.DonationsAllowed {
			return nil, errs.ErrDonationsOff
		}
		feeBps = 0
	}
	if !own && feeBps > 0 {
		return nil, errs.ErrFeeNeedsCollector
	}
	seller, err := o.sellerFor(ctx, wallet, app, req.SellerID, charge.Method)
	if err != nil {
		return nil, err
	}
	provider, err := o.Apps.Provider(app)
	if err != nil {
		return nil, err
	}

	expiresAt, err := deadline(wallet, req.ExpiresAt, charge.Method)
	if err != nil {
		return nil, err
	}

	intent, reused, err := o.openIntent(ctx, wallet, req.Group, models.Intent{
		ID:           uuid.NewV7(),
		WalletID:     wallet.ID,
		SellerID:     seller.ID,
		CollectorID:  app.CollectorID,
		AmountCents:  req.AmountCents,
		Currency:     req.Currency,
		Sandbox:      wallet.Sandbox,
		Provider:     seller.Provider,
		Status:       models.IntentStatusPending,
		ProviderData: json.RawMessage(`{}`), // the column is NOT NULL
		Metadata:     metadata,
		ExternalID:   req.ExternalID,
		Donation:     donation,
		FeeBps:       &feeBps,
		FeeCents:     feeCents(req.AmountCents, feeBps),
		ExpiresAt:    expiresAt,
		Method:       &charge.Method,
	}, charge)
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

	charged, err := o.charge(ctx, provider, intent, charge, reused)
	o.auditCharge(ctx, intent, reused, err)
	return charged, err
}

func metadataOf(metadata *map[string]any) (*json.RawMessage, error) {
	var raw json.RawMessage
	if metadata != nil {
		var err error
		raw, err = json.Marshal(metadata)
		if err != nil {
			return nil, errs.ErrInvalidMetadata
		}
	}
	return &raw, nil
}

// sellerFor is a wallet's seller, when they can take a new payment.
func (o *Operations) sellerFor(ctx context.Context, wallet *models.Wallet, app models.ProviderApp, sellerID uuid.UUID, method models.PaymentMethod) (*models.Seller, error) {
	seller, err := o.DB.GetSeller(ctx, sqlc.GetSellerParams{ID: sellerID, Sandbox: app.Sandbox, CollectorID: app.CollectorID})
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
	if seller.Paused {
		return nil, &errs.SellerPausedError{SellerID: seller.ID}
	}
	if !seller.Takes(method) {
		return nil, &errs.MethodNotAvailableError{SellerID: seller.ID, Method: string(method)}
	}
	return seller, nil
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
func (o *Operations) charge(ctx context.Context, provider apps.Provider, intent *models.Intent, charge *models.Charge, reused bool) (*models.Intent, error) {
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

	updated, err := o.save(ctx, intent)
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
			err = o.DB.SaveGroup(ctx, sqlc.SaveGroupParams{WalletID: wallet.ID, ID: group.ID, Label: group.Label})
			if err != nil {
				return nil, err
			}
			intent.GroupID = &group.ID
		}
		created, err := o.create(ctx, &intent)
		if err != nil {
			return nil, err
		}
		// Saving it waited for a deletion of the wallet to finish, if there
		// was one, so this sees it.
		deleted, err := o.DB.IsWalletDeleted(ctx, wallet.ID)
		if err != nil {
			return nil, err
		}
		if deleted {
			return nil, errs.ErrWalletDeleted
		}
		err = o.DB.SaveCardAttempt(ctx, sqlc.SaveCardAttemptParams{IntentID: created.ID, Fingerprints: fingerprints})
		if err != nil {
			return nil, err
		}
		return created, o.saveItems(ctx, created.ID, charge.Items)
	}
	var opened *models.Intent
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if intent.ExternalID == nil || *intent.ExternalID == "" {
			opened, err = create(ctx)
			return err
		}
		err := o.DB.LockIntentExternalID(ctx, orderKey(intent.WalletID, *intent.ExternalID))
		if err != nil {
			return err
		}
		opened, err = o.DB.GetIntentByExternalID(ctx, sqlc.GetIntentByExternalIDParams{WalletID: intent.WalletID, Sandbox: intent.Sandbox, ExternalID: *intent.ExternalID})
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

func (o *Operations) saveItems(ctx context.Context, intentID uuid.UUID, items []models.Item) error {
	for _, item := range items {
		err := o.DB.CreateIntentItem(ctx, sqlc.CreateIntentItemParams{
			IntentID: intentID, ItemID: item.ItemID, Name: item.Name, Quantity: item.Quantity, UnitPriceCents: item.UnitPriceCents,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (o *Operations) create(ctx context.Context, intent *models.Intent) (*models.Intent, error) {
	return o.DB.CreateIntent(ctx, sqlc.CreateIntentParams{
		ID: intent.ID, WalletID: intent.WalletID, SellerID: intent.SellerID, CollectorID: intent.CollectorID, AmountCents: intent.AmountCents,
		Currency: intent.Currency, Sandbox: intent.Sandbox, Provider: intent.Provider, Status: intent.Status, StatusDetail: intent.StatusDetail,
		ProviderData: intent.ProviderData, Metadata: intent.Metadata, ExternalID: intent.ExternalID, GroupID: intent.GroupID, FeeBps: intent.FeeBps,
		FeeCents: intent.FeeCents, ExpiresAt: intent.ExpiresAt, Method: intent.Method, Donation: intent.Donation,
	})
}

// save writes what the provider changed on a payment.
func (o *Operations) save(ctx context.Context, intent *models.Intent) (*models.Intent, error) {
	return o.DB.UpdateIntent(ctx, sqlc.UpdateIntentParams{
		ID: intent.ID, Status: intent.Status, StatusDetail: intent.StatusDetail, ProviderData: intent.ProviderData,
		FeeReceivedCents: intent.FeeReceivedCents, FeeRefundedCents: intent.FeeRefundedCents, PaidAt: intent.PaidAt,
		Checkout: &models.Checkout{Pix: intent.Pix, NextAction: intent.NextAction},
	})
}

// orderKey names an order's lock, inside its wallet.
func orderKey(walletID uuid.UUID, orderID string) string { return walletID.String() + ":" + orderID }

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
	err := o.DB.FailUnchargedIntent(context.WithoutCancel(ctx), intent.ID)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "error marking intent failed",
			slog.String("intent_id", intent.ID.String()),
			telemetry.Err(err),
		)
	}
}

func (o *Operations) GetIntent(ctx context.Context, intentID uuid.UUID) (*models.Intent, error) {
	intent, err := o.DB.GetIntentByID(ctx, intentID)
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
	items, err := o.DB.ListIntentItems(ctx, intent.ID)
	if err != nil {
		return nil, err
	}
	intent.Items = items
	return intent, nil
}

// HardCreateIntent saves a payment as it is, for tests of an app.
func (o *Operations) HardCreateIntent(ctx context.Context, req models.HardCreateIntentRequest) (*models.Intent, error) {
	providerData, err := json.Marshal(req.ProviderData)
	if err != nil {
		return nil, errs.ErrInvalidProviderData
	}
	metadata, err := metadataOf(req.Metadata)
	if err != nil {
		return nil, err
	}
	if !o.TestMode {
		return nil, errs.ErrTestModeOnly
	}
	_, err = o.Authz.Wallet(ctx, req.WalletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}

	intent := &models.Intent{
		ID: uuid.NewV7(), WalletID: req.WalletID, SellerID: req.SellerID, CollectorID: req.CollectorID, AmountCents: req.AmountCents,
		Currency: req.Currency, Sandbox: req.Sandbox != nil && *req.Sandbox, Provider: req.Provider, Status: req.Status,
		ProviderData: providerData, Metadata: metadata, ExternalID: req.ExternalID,
	}
	if req.Group != nil {
		err = o.DB.SaveGroup(ctx, sqlc.SaveGroupParams{WalletID: req.WalletID, ID: req.Group.ID, Label: req.Group.Label})
		if err != nil {
			return nil, err
		}
		intent.GroupID = &req.Group.ID
	}
	return o.create(ctx, intent)
}

// TestmodeRefundIntent simulates a confirmed refund without contacting a
// provider, flipping a succeeded intent to refunded and writing a synthetic
// refund marker in provider_data.
func (o *Operations) TestmodeRefundIntent(ctx context.Context, intentID uuid.UUID) (*models.Intent, error) {
	if !o.TestMode {
		return nil, errs.ErrTestModeOnly
	}
	intent, err := o.DB.GetIntentByID(ctx, intentID)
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

	return o.save(ctx, intent)
}
