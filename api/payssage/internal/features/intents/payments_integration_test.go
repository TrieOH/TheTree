package intents_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"payssage/errs"
	"payssage/internal/apps"
	"payssage/internal/authz"
	"payssage/internal/features/collectors"
	"payssage/internal/features/intents"
	"payssage/internal/features/orgs"
	"payssage/internal/features/sellers"
	"payssage/internal/features/wallets"
	"payssage/internal/seal"
	"payssage/internal/sqlc"
	"payssage/models"
	"payssage/ports"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/testdb"
)

// scriptedProvider is a payment provider whose answers the test writes.
type scriptedProvider struct {
	ports.Provider

	checkout func(ctx context.Context, intent *models.Intent) error
}

func (p *scriptedProvider) Checkout(ctx context.Context, intent *models.Intent, _ *models.Charge) error {
	return p.checkout(ctx, intent)
}

func (p *scriptedProvider) Refresh(context.Context, *models.Intent) error {
	return errs.ErrNoPaymentAtProvider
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
		WITH s AS (INSERT INTO sellers (wallet_id, provider) VALUES ($1, 'mercadopago') RETURNING id, wallet_id)
		, c AS (INSERT INTO collectors (wallet_id, provider, name, client_id, secrets, enabled)
			VALUES ($1, 'mercadopago', 'app', 'app', '{}', true) RETURNING id)
		INSERT INTO seller_connections (seller_id, sandbox, wallet_id, provider_user_id, credentials, collector_id)
		SELECT s.id, false, wallet_id, 'mp-1', '{}', c.id FROM s, c RETURNING seller_id`, p.walletID).Scan(&p.sellerID)
	if err != nil {
		t.Fatal(err)
	}

	vault, err := seal.NewVault(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	collectorsRepo := collectors.NewRepo(q)
	orgsRepo, walletsRepo := orgs.NewRepo(q), wallets.NewRepo(q)
	p.ops = intents.New(intents.Deps{
		Intents: p.repo,
		Refunds: intents.NewRefundRepo(q),
		Wallets: walletsRepo,
		Orgs:    orgsRepo,
		Sellers: sellers.NewRepo(q),
		Authz:   authz.New(orgsRepo, walletsRepo),
		Tx:      database.NewPGXTxRunner(pool),
		Jobs:    noJobs{},
		Vault:   vault,
		Apps: &apps.Apps{
			Collectors: collectorsRepo, Vault: vault,
			Providers: map[string]func(models.ProviderApp) ports.Provider{apps.MercadoPago: func(models.ProviderApp) ports.Provider { return p.provider }},
		},
	})
	return p
}

// noJobs drops the checks a checkout queues: these tests are about its answer.
type noJobs struct{ libjobs.DelayedEnqueuer }

func (noJobs) EnqueueAfter(context.Context, libjobs.Job, time.Duration) error { return nil }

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

func (p *payments) request() models.CheckoutRequest {
	return models.CheckoutRequest{
		WalletID: p.walletID, SellerID: p.sellerID, Currency: "BRL", AmountCents: 1000,
		Method: new(models.PaymentMethodCard), Buyer: &models.Buyer{Email: "b@example.com", Document: "12345678909"}, Card: &models.Card{Token: "t"},
	}
}

// charge answers a checkout the way a provider does after creating a payment.
func charge(status models.IntentStatus) func(context.Context, *models.Intent) error {
	return func(_ context.Context, intent *models.Intent) error {
		intent.Status = status
		intent.ProviderData = json.RawMessage(`{"transaction_id":"42"}`)
		return nil
	}
}

// Checkout saves the intent before the provider answers, when it has no
// provider data yet, and the column takes no null.
func TestCheckout_SavesTheIntentAndItsPayment(t *testing.T) {
	p := newPayments(t)
	p.provider.checkout = charge(models.IntentStatusPending)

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

func (p *payments) orderRequest() models.CheckoutRequest {
	req := p.request()
	req.ExternalID = new("order-1")
	return req
}

// One order is charged once, however many times its checkout is retried
// while its payment is open or paid.
func TestCheckout_RetryReturnsTheSameIntent(t *testing.T) {
	for _, status := range []models.IntentStatus{
		models.IntentStatusPending, models.IntentStatusProcessing, models.IntentStatusSucceeded,
	} {
		t.Run(string(status), func(t *testing.T) {
			p := newPayments(t)
			charges := 0
			p.provider.checkout = func(ctx context.Context, intent *models.Intent) error {
				charges++
				return charge(status)(ctx, intent)
			}
			first, err := p.ops.Checkout(p.ctx, p.orderRequest())
			if err != nil {
				t.Fatal(err)
			}
			second, err := p.ops.Checkout(p.ctx, p.orderRequest())
			if err != nil {
				t.Fatal(err)
			}
			if second.ID != first.ID || charges != 1 {
				t.Errorf("retry gave intent %s after %d charges, want %s after 1", second.ID, charges, first.ID)
			}
		})
	}
}

// An order whose payment didn't go through, or was given back, can be paid
// again.
func TestCheckout_NewAttemptAfterAFinishedOne(t *testing.T) {
	for _, status := range []models.IntentStatus{
		models.IntentStatusRejected, models.IntentStatusCancelled, models.IntentStatusFailed, models.IntentStatusRefunded,
	} {
		t.Run(string(status), func(t *testing.T) {
			p := newPayments(t)
			p.provider.checkout = charge(status)
			first, err := p.ops.Checkout(p.ctx, p.orderRequest())
			if err != nil {
				t.Fatal(err)
			}
			second, err := p.ops.Checkout(p.ctx, p.orderRequest())
			if err != nil {
				t.Fatal(err)
			}
			if second.ID == first.ID {
				t.Error("the finished intent was returned, want a new one")
			}
		})
	}
}

// When the provider's answer is lost, a retry sends the same intent, whose
// id is the provider's idempotency key. Even a refusal leaves it open, as
// the lost attempt may have charged.
func TestCheckout_RetryAfterALostAnswerSendsTheSameIntent(t *testing.T) {
	p := newPayments(t)
	var sent []uuid.UUID
	answers := []error{errs.ErrProviderRequestFailed, &errs.ProviderError{Status: 400}, nil}
	p.provider.checkout = func(ctx context.Context, intent *models.Intent) error {
		answer := answers[len(sent)]
		sent = append(sent, intent.ID)
		if answer != nil {
			return answer
		}
		return charge(models.IntentStatusSucceeded)(ctx, intent)
	}

	for range 2 {
		_, err := p.ops.Checkout(p.ctx, p.orderRequest())
		if err == nil {
			t.Fatal("want the provider's error")
		}
	}
	got, err := p.ops.Checkout(p.ctx, p.orderRequest())
	if err != nil {
		t.Fatal(err)
	}
	if sent[1] != sent[0] || sent[2] != sent[0] || got.Status != models.IntentStatusSucceeded {
		t.Errorf("sent intents %v and got %s, want one intent, succeeded", sent, got.Status)
	}
}

func TestCheckout_ExternalIDInUse(t *testing.T) {
	p := newPayments(t)
	p.provider.checkout = charge(models.IntentStatusPending)
	first, err := p.ops.Checkout(p.ctx, p.orderRequest())
	if err != nil {
		t.Fatal(err)
	}

	other := p.orderRequest()
	other.AmountCents++
	_, err = p.ops.Checkout(p.ctx, other)
	var inUse *errs.ExternalIDInUseError
	if !errors.As(err, &inUse) || inUse.IntentID != first.ID {
		t.Fatalf("err = %v, want external-id-in-use for %s", err, first.ID)
	}
}

// Without an external id there is nothing to match a retry by.
func TestCheckout_NoExternalID(t *testing.T) {
	p := newPayments(t)
	p.provider.checkout = charge(models.IntentStatusPending)
	first, err := p.ops.Checkout(p.ctx, p.request())
	if err != nil {
		t.Fatal(err)
	}
	second, err := p.ops.Checkout(p.ctx, p.request())
	if err != nil {
		t.Fatal(err)
	}
	if second.ID == first.ID {
		t.Error("two checkouts without an external id shared an intent")
	}
}

// A checkout that arrives while another one of the same order is still
// saving its intent waits for it, and then uses that intent.
func TestCheckout_WaitsForASimultaneousOne(t *testing.T) {
	p := newPayments(t)
	p.provider.checkout = charge(models.IntentStatusSucceeded)
	req := p.orderRequest()

	var first *models.Intent
	second := make(chan *models.Intent, 1)
	err := p.ops.Tx.WithinTx(p.ctx, func(ctx context.Context) error {
		err := p.repo.LockExternalID(ctx, p.walletID, *req.ExternalID)
		if err != nil {
			return err
		}
		first, err = p.repo.Create(ctx, models.Intent{
			ID: uuid.NewV7(), WalletID: p.walletID, SellerID: p.sellerID, AmountCents: req.AmountCents, Currency: req.Currency,
			Provider: "mercadopago", Status: models.IntentStatusPending, ProviderData: json.RawMessage(`{}`), ExternalID: req.ExternalID,
		})
		if err != nil {
			return err
		}

		go func() {
			got, err := p.ops.Checkout(p.ctx, req)
			if err != nil {
				t.Error(err)
			}
			second <- got
		}()
		select {
		case <-second:
			t.Error("the second checkout didn't wait for the first")
			second <- nil
		case <-time.After(300 * time.Millisecond):
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := <-second; got == nil || got.ID != first.ID {
		t.Errorf("the second checkout got %v, want intent %s", got, first.ID)
	}
}

// A refusal must not undo a payment that a retry or a webhook recorded.
func TestFailUncharged_KeepsARecordedPayment(t *testing.T) {
	p := newPayments(t)
	charged := p.saved(t, models.IntentStatusPending, `{"transaction_id":"42"}`)
	err := p.repo.FailUncharged(p.ctx, charged.ID)
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.repo.GetByID(p.ctx, charged.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != models.IntentStatusPending {
		t.Errorf("status = %q, want pending", got.Status)
	}
}
