package mercado_pago_provider

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"
	"uuid"

	"payssage/models"
)

func fastRetries(t *testing.T) {
	t.Helper()
	old := mpRetryBackoff
	mpRetryBackoff = time.Millisecond
	t.Cleanup(func() { mpRetryBackoff = old })
}

func scriptedProvider(t *testing.T, seller *models.Seller, wallet *models.Wallet, mp *mpServer) *Provider {
	t.Helper()
	return newProvider(t, mp, deps{sellers: sellerRepo(t, seller), wallets: walletRepo(t, wallet)})
}

// keys are the idempotency keys of every attempt, in order.
func keys(mp *mpServer) []string {
	reqs := mp.all()
	out := make([]string, 0, len(reqs))
	for _, r := range reqs {
		out = append(out, r.header.Get("X-Idempotency-Key"))
	}
	return out
}

var dropped = reply{drop: true}

// A timed-out payment is retried under the same key, so MercadoPago answers
// with the payment it already created instead of charging twice.
func TestCheckout_RetriesUnderTheIntentKey(t *testing.T) {
	fastRetries(t)
	wallet := &models.Wallet{ID: uuid.New()}
	seller := testSeller(wallet.ID)
	intent := testIntent(wallet.ID, seller.ID)
	mp := newMP(t,
		dropped,
		reply{status: http.StatusBadGateway, body: `{"message":"bad gateway"}`},
		created(mpApproved),
	)

	err := scriptedProvider(t, seller, wallet, mp).Checkout(context.Background(), intent, json.RawMessage(cardCheckoutData))
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	if len(keys(mp)) != 3 {
		t.Fatalf("want 3 attempts, got %d", len(keys(mp)))
	}
	for _, k := range keys(mp) {
		if k != intent.ID.String() {
			t.Fatalf("every attempt must send the intent's key %s, got %v", intent.ID, keys(mp))
		}
	}
	if intent.Status != models.IntentStatusSucceeded {
		t.Fatalf("want the retried payment's status, got %q", intent.Status)
	}
}

// A 4xx is MercadoPago's final answer: no retry.
func TestCheckout_DoesNotRetryA4xx(t *testing.T) {
	fastRetries(t)
	wallet := &models.Wallet{ID: uuid.New()}
	seller := testSeller(wallet.ID)
	mp := newMP(t, reply{status: http.StatusBadRequest, body: `{"message":"invalid card token","cause":[{"code":"2006"}]}`})

	err := scriptedProvider(t, seller, wallet, mp).Checkout(context.Background(), testIntent(wallet.ID, seller.ID), json.RawMessage(cardCheckoutData))
	if err == nil {
		t.Fatal("want the 4xx as an error")
	}
	if len(keys(mp)) != 1 {
		t.Fatalf("a 4xx must not be retried, got %d attempts", len(keys(mp)))
	}
}

// The attempts are bounded: a provider that keeps failing surfaces the error.
func TestCheckout_StopsAfterTheLastAttempt(t *testing.T) {
	fastRetries(t)
	wallet := &models.Wallet{ID: uuid.New()}
	seller := testSeller(wallet.ID)
	mp := newMP(t, dropped)

	err := scriptedProvider(t, seller, wallet, mp).Checkout(context.Background(), testIntent(wallet.ID, seller.ID), json.RawMessage(cardCheckoutData))
	if err == nil {
		t.Fatal("want an error after the last attempt")
	}
	if len(keys(mp)) != mpWriteAttempts {
		t.Fatalf("want %d attempts, got %d", mpWriteAttempts, len(keys(mp)))
	}
}

// A refund's key is the intent's refund key, the same on every call.
func TestRefund_SendsTheIntentRefundKey(t *testing.T) {
	fastRetries(t)
	wallet := &models.Wallet{ID: uuid.New()}
	seller := testSeller(wallet.ID)
	intent := refundTestIntent(wallet.ID)
	mp := newMP(t, dropped, created(`{"id": 42, "status": "approved", "amount": 10.5}`))

	_, err := scriptedProvider(t, seller, wallet, mp).Refund(context.Background(), intent)
	if err != nil {
		t.Fatalf("Refund: %v", err)
	}
	want := intent.ID.String() + "-refund"
	if len(keys(mp)) != 2 || keys(mp)[0] != want || keys(mp)[1] != want {
		t.Fatalf("want two attempts with key %q, got %v", want, keys(mp))
	}
}
