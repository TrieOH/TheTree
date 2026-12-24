package mercado_pago_provider

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"
	"uuid"

	"payssage/errs"
	"payssage/models"
)

func refundTestIntent(walletID uuid.UUID) *models.Intent {
	intent := testIntent(walletID, uuid.MustParse("22222222-2222-2222-2222-222222222222"))
	raw, _ := json.Marshal(&models.MercadoPagoIntentData{TransactionID: "174515095132"})
	intent.ProviderData = raw
	intent.Status = models.IntentStatusSucceeded
	return intent
}

// TestRefund_SendsFullRefund pins the refund op: it POSTs to the MP refunds
// endpoint with the seller token + idempotency key and an empty body (all of
// it), and leaves the intent alone: reading the payment settles it.
func TestRefund_SendsFullRefund(t *testing.T) {
	walletID := uuid.New()
	mp := newMP(t, created(`{"id": 987654321, "status": "approved", "status_detail": "refunded", "amount": 1000.0}`))
	p := newProvider(t, mp, deps{sellers: sellerRepo(t, testSeller(walletID))})

	intent := refundTestIntent(walletID)
	got, err := p.Refund(context.Background(), intent, fullRefund(intent))
	if err != nil {
		t.Fatalf("Refund: %v", err)
	}

	req := mp.last(t)
	if req.method != http.MethodPost || req.path != "/v1/payments/174515095132/refunds" {
		t.Errorf("refund = %s %s, want POST /v1/payments/174515095132/refunds", req.method, req.path)
	}
	if req.header.Get("Authorization") != "Bearer TEST_SELLER_AT" {
		t.Errorf("refund Authorization = %q, want the seller's token", req.header.Get("Authorization"))
	}
	body := req.body
	if len(body) != 0 {
		t.Errorf("refund body = %v, want empty (full refund)", body)
	}

	if intent.Status != models.IntentStatusSucceeded {
		t.Errorf("intent status = %q, want it left alone", intent.Status)
	}
	if *got != (models.ProviderRefund{ID: "987654321", AmountCents: 100000}) {
		t.Errorf("refund = %+v, want 987654321 of 100000", got)
	}
}

func fullRefund(intent *models.Intent) *models.Refund {
	return &models.Refund{ID: uuid.NewV7(), AmountCents: intent.AmountCents}
}

func TestRefund_NoTransactionIDConflicts(t *testing.T) {
	walletID := uuid.New()
	mp := newMP(t, created("{}"))
	p := newProvider(t, mp, deps{sellers: sellerRepo(t, testSeller(walletID))})

	intent := testIntent(walletID, uuid.MustParse("22222222-2222-2222-2222-222222222222"))
	// Valid provider_data JSON but no transaction id — the real pre-checkout
	// shape for an intent that never reached the provider.
	intent.ProviderData = json.RawMessage(`{}`)
	_, err := p.Refund(context.Background(), intent, fullRefund(intent))
	if !errors.Is(err, errs.ErrNoTransactionToRefund) {
		t.Fatalf("expected conflict for missing transaction id, got %v", err)
	}
	if n := len(mp.all()); n != 0 {
		t.Fatalf("no refund may reach MercadoPago, got %d requests", n)
	}
}

func TestRefund_RevokedSellerConflicts(t *testing.T) {
	walletID := uuid.New()
	seller := testSeller(walletID)
	revokedAt := new(time.Now())
	seller.RevokedAt = revokedAt
	mp := newMP(t, created("{}"))
	p := newProvider(t, mp, deps{sellers: sellerRepo(t, seller)})

	_, err := p.Refund(context.Background(), refundTestIntent(walletID), &models.Refund{AmountCents: 1})
	if !errors.As(err, new(*errs.SellerRevokedError)) {
		t.Fatalf("expected conflict for revoked seller, got %v", err)
	}
	if n := len(mp.all()); n != 0 {
		t.Fatalf("no refund may reach MercadoPago, got %d requests", n)
	}
}
