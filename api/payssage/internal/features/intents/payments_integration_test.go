package intents_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"uuid"

	"payssage/errs"
	"payssage/internal/authz"
	"payssage/internal/features/collectors"
	"payssage/internal/features/intents"
	"payssage/internal/features/orgs"
	"payssage/internal/features/sellers"
	"payssage/internal/features/wallets"
	"payssage/internal/providers"
	"payssage/internal/sqlc"
	"payssage/models"
	"payssage/ports"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/testdb"
)

// scriptedProvider is a payment provider whose answers the test writes.
type scriptedProvider struct {
	ports.PaymentAbstractionLayer

	checkout func(ctx context.Context, intent *models.Intent) error
	refund   func(ctx context.Context, intent *models.Intent) (json.RawMessage, error)
}

func (p *scriptedProvider) Checkout(ctx context.Context, intent *models.Intent, _ json.RawMessage) error {
	return p.checkout(ctx, intent)
}

func (p *scriptedProvider) Refund(ctx context.Context, intent *models.Intent) (json.RawMessage, error) {
	return p.refund(ctx, intent)
}

// payments is the intents feature on a real database, with one personal
// wallet and its seller. ctx carries the wallet's owner.
type payments struct {
	ops      *intents.Operations
	repo     *intents.Repo
	provider *scriptedProvider
	ctx      context.Context //nolint:containedctx // the test's signed-in caller
	walletID uuid.UUID
	sellerID uuid.UUID
}

func newPayments(t *testing.T) *payments {
	t.Helper()
	pool := testdb.Postgres(t, "../../../db/migrations")
	q := sqlc.New(pool)
	ownerID := uuid.NewV7()
	p := &payments{
		repo:     intents.NewRepo(q),
		provider: &scriptedProvider{},
		ctx:      idx.WithIdentity(context.Background(), &idx.Identity{Sub: idx.Subject{ID: ownerID}}),
	}

	err := pool.QueryRow(p.ctx, `INSERT INTO wallets (owner_id, name) VALUES ($1, 'w') RETURNING id`, ownerID).Scan(&p.walletID)
	if err != nil {
		t.Fatal(err)
	}
	err = pool.QueryRow(p.ctx, `
		INSERT INTO sellers (wallet_id, provider, provider_user_id, credentials)
		VALUES ($1, 'mercadopago', 'mp-1', '{}') RETURNING id`, p.walletID).Scan(&p.sellerID)
	if err != nil {
		t.Fatal(err)
	}

	orgsRepo, walletsRepo := orgs.NewRepo(q), wallets.NewRepo(q)
	p.ops = intents.New(intents.Deps{
		Intents:    p.repo,
		Wallets:    walletsRepo,
		Orgs:       orgsRepo,
		Collectors: collectors.NewRepo(q),
		Sellers:    sellers.NewRepo(q),
		Authz:      authz.New(orgsRepo, walletsRepo),
		Registry: providers.PaymentProviders{
			Payments: map[providers.AvailableProviders]ports.PaymentAbstractionLayer{providers.MercadoPagoProvider: p.provider},
		},
	})
	return p
}

func (p *payments) saved(t *testing.T, status models.IntentStatus, providerData string) *models.Intent {
	t.Helper()
	intent, err := p.repo.Create(p.ctx, models.Intent{
		ID: uuid.NewV7(), WalletID: p.walletID, SellerID: p.sellerID, AmountCents: 1000, Currency: "BRL",
		Provider: "mercadopago", Status: status, ProviderData: json.RawMessage(providerData),
	})
	if err != nil {
		t.Fatal(err)
	}
	return intent
}

func providerData(t *testing.T, intent *models.Intent) models.MercadoPagoIntentData {
	t.Helper()
	var data models.MercadoPagoIntentData
	err := json.Unmarshal(intent.ProviderData, &data)
	if err != nil {
		t.Fatalf("provider_data %s: %v", intent.ProviderData, err)
	}
	return data
}

// The payment.refunded webhook can land while the refund request is still
// running. The refund must not write the older status back over it.
func TestRefundIntent_KeepsAWebhookThatArrivesFirst(t *testing.T) {
	p := newPayments(t)
	intent := p.saved(t, models.IntentStatusSucceeded, `{"transaction_id":"42","order_status":"approved"}`)
	p.provider.refund = func(ctx context.Context, read *models.Intent) (json.RawMessage, error) {
		webhook := *read
		webhook.Status = models.IntentStatusRefunded
		webhook.ProviderData = json.RawMessage(`{"transaction_id":"42","order_status":"refunded"}`)
		_, err := p.repo.Update(ctx, webhook)
		return json.RawMessage(`{"refund_id":"7"}`), err
	}

	got, err := p.ops.RefundIntent(p.ctx, intent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != models.IntentStatusRefunded {
		t.Errorf("status = %q, want refunded", got.Status)
	}
	data := providerData(t, got)
	if data.OrderStatus != "refunded" || data.RefundID == nil || *data.RefundID != "7" {
		t.Errorf("provider_data = %s, want the webhook's order status and the refund id", got.ProviderData)
	}
}

// The other order: a webhook that read the intent before the refund was
// recorded must not erase the refund's fields.
func TestUpdate_KeepsProviderDataWrittenSinceTheRead(t *testing.T) {
	p := newPayments(t)
	stale := p.saved(t, models.IntentStatusSucceeded, `{"transaction_id":"42"}`)
	_, err := p.repo.MergeProviderData(p.ctx, stale.ID, json.RawMessage(`{"refund_id":"7"}`))
	if err != nil {
		t.Fatal(err)
	}

	stale.Status = models.IntentStatusRefunded
	got, err := p.repo.Update(p.ctx, *stale)
	if err != nil {
		t.Fatal(err)
	}
	data := providerData(t, got)
	if data.RefundID == nil || data.TransactionID != "42" {
		t.Errorf("provider_data = %s, want the refund id kept", got.ProviderData)
	}
}

func (p *payments) request() models.CheckoutRequest {
	return models.CheckoutRequest{WalletID: p.walletID, SellerID: p.sellerID, Currency: "BRL", AmountCents: 1000}
}

// charge answers a checkout the way a provider does after creating a payment.
func charge(status models.IntentStatus, transactionID string) func(context.Context, *models.Intent) error {
	return func(_ context.Context, intent *models.Intent) error {
		intent.Status = status
		intent.ProviderData = json.RawMessage(`{"transaction_id":"` + transactionID + `"}`)
		return nil
	}
}

// Checkout saves the intent before the provider answers, when it has no
// provider data yet, and the column takes no null.
func TestCheckout_SavesTheIntentAndItsPayment(t *testing.T) {
	p := newPayments(t)
	p.provider.checkout = charge(models.IntentStatusPending, "42")

	got, err := p.ops.Checkout(p.ctx, p.request())
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != models.IntentStatusPending || providerData(t, got).TransactionID != "42" {
		t.Errorf("intent = %s %s, want pending with the payment's id", got.Status, got.ProviderData)
	}
}

func TestCheckout_MarksARefusedIntentFailed(t *testing.T) {
	p := newPayments(t)
	var id uuid.UUID
	p.provider.checkout = func(_ context.Context, intent *models.Intent) error {
		id = intent.ID
		return &errs.ProviderError{Provider: "mercadopago", Status: 400, Message: "bad token"}
	}

	_, err := p.ops.Checkout(p.ctx, p.request())
	if !errors.As(err, new(*errs.ProviderError)) {
		t.Fatalf("err = %v, want the provider's", err)
	}
	got, err := p.repo.GetByID(p.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != models.IntentStatusFailed {
		t.Errorf("status = %q, want failed", got.Status)
	}
}
