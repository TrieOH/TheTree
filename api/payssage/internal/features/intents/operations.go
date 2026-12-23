// Package intents is the intents feature: its repo, handlers and operations.
// Build wires it.
package intents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"payssage/errs"
	"payssage/internal/authz"
	"payssage/internal/providers"
	"payssage/models"
	"payssage/ports"
	"uuid"

	"github.com/TrieOH/ts/kit/telemetry"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Deps struct {
	Intents    ports.IntentRepo
	Wallets    ports.WalletRepo
	Orgs       ports.OrganizationRepo
	Collectors ports.CollectorRepo
	Sellers    ports.SellerRepo
	Authz      *authz.Service
	Registry   providers.PaymentProviders
	TestMode   bool // allows the /testmode routes
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// cancellableStatuses is the set of intent statuses that can still be
// canceled. Anything outside this set has already reached a terminal
// or provider-settled state and cannot be canceled.
var cancellableStatuses = map[models.IntentStatus]bool{
	models.IntentStatusPending:    true,
	models.IntentStatusProcessing: true,
}

func (o *Operations) CancelIntent(ctx context.Context, intentID uuid.UUID) (*models.Intent, error) {
	intent, err := o.Intents.GetByID(ctx, intentID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Wallet(ctx, intent.WalletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}

	if !cancellableStatuses[intent.Status] {
		return nil, &errs.IntentStatusError{Action: "cancelled", IntentStatus: string(intent.Status)}
	}

	providerEnum, err := providers.FromString(ctx, intent.Provider)
	if err != nil {
		return nil, err
	}
	provider, ok := o.Registry.Payments[providerEnum]
	if !ok {
		return nil, errs.ErrProviderNotImplemented
	}

	err = provider.CancelPendingPayment(ctx, intent)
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

	return updated, nil
}

// Checkout encodes the request's provider data and metadata, then creates
// the intent and runs the provider checkout.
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
		ExternalID:    req.ExternalID,
		ExternalGroup: req.ExternalGroup,
	})
}

func (o *Operations) checkout(ctx context.Context, payload models.CreateIntentInput) (*models.Intent, error) {
	seller, err := o.Sellers.GetByID(ctx, payload.SellerID)
	if err != nil {
		return nil, err
	}

	wallet, err := o.Wallets.GetByID(ctx, payload.WalletID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Wallet(ctx, wallet.ID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}

	if seller.WalletID != wallet.ID {
		return nil, errs.ErrSellerNotInWallet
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

	providerEnum, err := providers.FromString(ctx, seller.Provider)
	if err != nil {
		return nil, err
	}
	provider, ok := o.Registry.Payments[providerEnum]
	if !ok {
		return nil, errs.ErrProviderNotImplemented
	}

	id := uuid.NewV7()
	intent := &models.Intent{
		ID:            id,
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
	}

	// Save the intent before charging, so a charge never exists without its
	// intent: the payment webhook finds it, and nothing is lost if the
	// update below fails.
	_, err = o.Intents.Create(ctx, *intent)
	if err != nil {
		return nil, err
	}

	err = provider.Checkout(ctx, intent, payload.CheckoutData)
	if err != nil {
		o.failCheckout(ctx, intent, err)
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

	return updated, nil
}

// failCheckout marks a saved intent failed when its checkout surely created
// no payment. When the outcome is unknown (the request never got an answer,
// or the provider answered 5xx) the intent stays pending: the provider may
// have charged, and the payment webhook settles it.
func (o *Operations) failCheckout(ctx context.Context, intent *models.Intent, cause error) {
	var perr *errs.ProviderError
	if errors.Is(cause, errs.ErrProviderRequestFailed) || (errors.As(cause, &perr) && perr.Status >= 500) {
		return
	}
	intent.Status = models.IntentStatusFailed
	_, err := o.Intents.Update(context.WithoutCancel(ctx), *intent)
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
	_, err = o.Authz.Wallet(ctx, intent.WalletID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}

	return intent, nil
}

// HardCreateIntent encodes the request's provider data and metadata,
// defaults Sandbox to false, then inserts the intent through HardCreate.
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

	ident, err := idx.RequireIdentity(ctx)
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

// RefundIntent reverses an approved (succeeded) payment intent — full refund only
// in v1 (no amount). The provider records the refund in provider_data but
// the intent status stays `succeeded`; the payment.refunded webhook is what
// flips it (webhook-only confirmation, mirroring approval, D3).
func (o *Operations) RefundIntent(ctx context.Context, intentID uuid.UUID) (*models.Intent, error) {
	intent, err := o.Intents.GetByID(ctx, intentID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Wallet(ctx, intent.WalletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}

	// Guard: only succeeded intents are refundable. An already-refunded
	// intent is an idempotent no-op (duplicate organizer clicks get the
	// current intent back, never a second refund).
	if intent.Status == models.IntentStatusRefunded {
		return intent, nil
	}
	if intent.Status != models.IntentStatusSucceeded {
		return nil, &errs.IntentStatusError{Action: "refunded", IntentStatus: string(intent.Status)}
	}

	providerEnum, err := providers.FromString(ctx, intent.Provider)
	if err != nil {
		return nil, err
	}
	provider, ok := o.Registry.Payments[providerEnum]
	if !ok {
		return nil, errs.ErrProviderNotImplemented
	}

	refund, err := provider.Refund(ctx, intent)
	if err != nil {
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

// TestmodeRefundIntent simulates a provider refund (only when TestMode is on, and
// only for the wallet's admins): flips a succeeded intent to refunded and
// stamps a fake refund marker in provider_data — no provider is contacted.
// Mirrors the real refund's postconditions so downstream systems observe
// the same state the payment.refunded webhook would produce.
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
		return intent, nil // idempotent
	}
	if intent.Status != models.IntentStatusSucceeded {
		return nil, &errs.IntentStatusError{Action: "refunded", IntentStatus: string(intent.Status)}
	}

	var pd models.MercadoPagoIntentData
	_ = json.Unmarshal(intent.ProviderData, &pd)
	fakeID := "testmode-refund-" + intent.ID.String()[:8]
	pd.RefundID = &fakeID
	status := "approved"
	pd.RefundStatus = &status
	pd.RefundAmountCents = &intent.AmountCents
	raw, err := json.Marshal(&pd)
	if err != nil {
		return nil, fmt.Errorf("marshal provider data: %w", err)
	}
	intent.ProviderData = raw
	intent.Status = models.IntentStatusRefunded

	return o.Intents.Update(ctx, *intent)
}
