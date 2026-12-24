package intents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"payssage/errs"
	"payssage/internal/authz"
	"payssage/internal/events"
	"payssage/internal/providers"
	"payssage/models"
	"payssage/ports"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

type Deps struct {
	Intents    ports.IntentRepo
	Wallets    ports.WalletRepo
	Orgs       ports.OrganizationRepo
	Collectors ports.CollectorRepo
	Sellers    ports.SellerRepo
	Authz      *authz.Service
	Registry   providers.PaymentProviders
	TestMode   bool
	Tx         database.TxRunner
	Events     *events.Emitter
	Jobs       libjobs.DelayedEnqueuer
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
		return nil, err
	}

	updated, err := o.Intents.Update(ctx, *intent)
	if err != nil {
		return nil, err
	}
	err = o.Events.Payment(ctx, updated, nil)
	if err != nil {
		// It is cancelled all the same, and the provider's webhook sends the
		// event too.
		telemetry.Log().ErrorContext(ctx, "cancelled but the app wasn't told",
			slog.String("intent_id", intent.ID.String()), telemetry.Err(err))
	}
	return updated, nil
}

// provider is the one the payment was made with, on the side it was made on,
// whatever side the wallet is on now.
func (o *Operations) provider(ctx context.Context, intent *models.Intent) (ports.PaymentAbstractionLayer, error) { //nolint:ireturn // the registry's
	name, err := providers.FromString(ctx, intent.Provider)
	if err != nil {
		return nil, err
	}
	provider, ok := o.Registry.Payments[providers.Side{Name: name, Sandbox: intent.Sandbox}]
	if !ok {
		return nil, errs.ErrProviderNotImplemented
	}
	return provider, nil
}

func (o *Operations) Checkout(ctx context.Context, req models.CheckoutRequest) (*models.Intent, error) {
	checkoutData, err := json.Marshal(req.CheckoutProviderData)
	if err != nil {
		return nil, errs.ErrInvalidCheckoutProviderData
	}
	var metadata json.RawMessage
	if req.Metadata != nil {
		metadata, err = json.Marshal(req.Metadata)
		if err != nil {
			return nil, errs.ErrInvalidMetadata
		}
	}
	return o.checkout(ctx, models.CreateIntentInput{
		WalletID:      req.WalletID,
		SellerID:      req.SellerID,
		Currency:      req.Currency,
		AmountCents:   req.AmountCents,
		CheckoutData:  checkoutData,
		Metadata:      &metadata,
		ExpiresAt:     req.ExpiresAt,
		ExternalID:    req.ExternalID,
		ExternalGroup: req.ExternalGroup,
	})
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

	seller, err := o.Sellers.GetByID(ctx, payload.SellerID, wallet.Sandbox)
	if err != nil {
		return nil, err
	}
	if seller.WalletID != wallet.ID {
		return nil, errs.ErrSellerNotInWallet
	}
	if !seller.Connected() {
		// Never the other side: that would charge for real in sandbox, or
		// hand out an order nobody paid.
		return nil, &errs.SellerNotConnectedError{SellerID: seller.ID, Sandbox: wallet.Sandbox}
	}

	var collectorID *uuid.UUID
	if wallet.CollectorID != nil {
		collector, err := o.Collectors.GetByID(ctx, *wallet.CollectorID)
		if err != nil {
			return nil, err
		}
		if collector.Provider != seller.Provider {
			return nil, errors.New("seller and collector providers do not match")
		}
		collectorID = &collector.ID
	}

	provider, err := o.provider(ctx, &models.Intent{Provider: seller.Provider, Sandbox: wallet.Sandbox})
	if err != nil {
		return nil, err
	}

	expiresAt, err := deadline(wallet, payload)
	if err != nil {
		return nil, err
	}

	intent, reused, err := o.openIntent(ctx, models.Intent{
		ID:            uuid.NewV7(),
		WalletID:      wallet.ID,
		SellerID:      seller.ID,
		CollectorID:   collectorID,
		AmountCents:   payload.AmountCents,
		Currency:      payload.Currency,
		Sandbox:       wallet.Sandbox,
		Provider:      seller.Provider,
		Status:        models.IntentStatusPending,
		ProviderData:  json.RawMessage(`{}`), // the column is NOT NULL
		Metadata:      payload.Metadata,
		ExternalID:    payload.ExternalID,
		ExternalGroup: payload.ExternalGroup,
		FeeBps:        &wallet.FeeBps,
		FeeCents:      feeCents(payload.AmountCents, wallet.FeeBps),
		ExpiresAt:     expiresAt,
	})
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

	return o.charge(ctx, provider, intent, payload.CheckoutData, reused)
}

// charge makes the payment of a saved intent at the provider.
func (o *Operations) charge(ctx context.Context, provider ports.PaymentAbstractionLayer, intent *models.Intent, data json.RawMessage, reused bool) (*models.Intent, error) {
	err := provider.Checkout(ctx, intent, data)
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
	return updated, nil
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
func (o *Operations) openIntent(ctx context.Context, intent models.Intent) (_ *models.Intent, reused bool, err error) {
	if intent.ExternalID == nil || *intent.ExternalID == "" {
		created, err := o.Intents.Create(ctx, intent)
		return created, false, err
	}

	var opened *models.Intent
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.Intents.LockExternalID(ctx, intent.WalletID, *intent.ExternalID)
		if err != nil {
			return err
		}
		opened, err = o.Intents.GetByExternalID(ctx, intent.WalletID, intent.Sandbox, *intent.ExternalID)
		switch {
		case errors.Is(err, database.ErrNotFound):
		case err != nil:
			return err
		case opened.SellerID != intent.SellerID || opened.AmountCents != intent.AmountCents || opened.Currency != intent.Currency:
			return &errs.ExternalIDInUseError{IntentID: opened.ID}
		case opened.Status.Open() || opened.Status == models.IntentStatusSucceeded:
			reused = true
			return nil
		}
		opened, err = o.Intents.Create(ctx, intent)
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
		ID:            id,
		WalletID:      req.WalletID,
		SellerID:      req.SellerID,
		CollectorID:   req.CollectorID,
		AmountCents:   req.AmountCents,
		Currency:      req.Currency,
		Sandbox:       req.Sandbox,
		Provider:      req.Provider,
		Status:        req.Status,
		ProviderData:  req.ProviderData,
		Metadata:      req.Metadata,
		ExternalID:    req.ExternalID,
		ExternalGroup: req.ExternalGroup,
	}

	return o.Intents.Create(ctx, *intent)
}

// ListIntentsByProfile lists the intents on an organization's wallets when
// organizationID is set, and otherwise the caller's own.
func (o *Operations) ListIntentsByProfile(ctx context.Context, organizationID *uuid.UUID) ([]models.Intent, error) {
	if organizationID != nil {
		org, err := o.Orgs.GetByID(ctx, *organizationID)
		if err != nil {
			return nil, err
		}
		_, err = o.Authz.Org(ctx, org.ID, models.OrganizationRoleMember)
		if err != nil {
			return nil, err
		}
		return o.Intents.ListByOrg(ctx, org.ID)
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

// RefundIntent issues a full refund for a succeeded intent and merges the
// provider's refund marker into provider_data; status stays succeeded until
// the payment.refunded webhook confirms it. Already-refunded intents are
// returned as-is.
func (o *Operations) RefundIntent(ctx context.Context, intentID uuid.UUID) (*models.Intent, error) {
	intent, err := o.Intents.GetByID(ctx, intentID)
	if err != nil {
		return nil, err
	}
	err = o.Authz.Refunds(ctx, intent.WalletID)
	if err != nil {
		return nil, err
	}

	return o.refund(ctx, intent)
}

func (o *Operations) refund(ctx context.Context, intent *models.Intent) (*models.Intent, error) {
	if intent.Status == models.IntentStatusRefunded {
		return intent, nil
	}
	if intent.Status != models.IntentStatusSucceeded {
		return nil, &errs.IntentStatusError{Action: "refunded", IntentStatus: string(intent.Status)}
	}

	provider, err := o.provider(ctx, intent)
	if err != nil {
		return nil, err
	}

	refund, err := provider.Refund(ctx, intent)
	if err != nil {
		err = o.afterFailure(ctx, intent, err, func(i *models.Intent) bool { return i.Status == models.IntentStatusRefunded })
		if err == nil {
			return intent, nil
		}
		telemetry.Log().ErrorContext(ctx, "error refunding payment",
			slog.String("provider", intent.Provider),
			slog.String("intent_id", intent.ID.String()),
			telemetry.Err(err),
		)
		return nil, err
	}

	// Only the refund's fields: the payment.refunded webhook may have
	// updated the intent since it was read above.
	return o.Intents.MergeProviderData(ctx, intent.ID, refund)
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
