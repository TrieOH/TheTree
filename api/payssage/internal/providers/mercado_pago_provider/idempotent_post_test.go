package mercado_pago_provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"
	"uuid"

	"payssage/internal/config"
	"payssage/models"

	"resty.dev/v3"
)

// scriptedRoundTripper answers each request with the next scripted step
// (an error or a status and body) and records every idempotency key sent.
type scriptedRoundTripper struct {
	steps []scriptStep
	keys  []string
}

type scriptStep struct {
	err    error
	status int
	body   string
}

func (s *scriptedRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	s.keys = append(s.keys, r.Header.Get("X-Idempotency-Key"))
	step := s.steps[min(len(s.keys), len(s.steps))-1]
	if step.err != nil {
		return nil, step.err
	}
	return &http.Response{
		StatusCode: step.status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewBufferString(step.body)),
		Request:    r,
	}, nil
}

func fastRetries(t *testing.T) {
	t.Helper()
	old := mpRetryBackoff
	mpRetryBackoff = time.Millisecond
	t.Cleanup(func() { mpRetryBackoff = old })
}

func scriptedProvider(seller *models.Seller, wallet *models.Wallet, rt *scriptedRoundTripper) *Provider {
	return &Provider{
		cfg:        config.MercadoPagoConfig{MpAccessToken: "TEST_ACCESS_TOKEN"},
		intents:    fakeIntents{},
		collectors: fakeCollectors{},
		sellers:    &fakeSellers{seller: seller},
		wallets:    &fakeWallets{wallet: wallet},
		httpClient: resty.New().SetTransport(rt),
	}
}

// A timed-out payment is retried under the same key, so MercadoPago answers
// with the payment it already created instead of charging twice.
func TestCheckout_RetriesUnderTheIntentKey(t *testing.T) {
	fastRetries(t)
	wallet := &models.Wallet{ID: uuid.New()}
	seller := testSeller(wallet.ID)
	intent := testIntent(wallet.ID, seller.ID)
	rt := &scriptedRoundTripper{steps: []scriptStep{
		{err: context.DeadlineExceeded},
		{status: http.StatusBadGateway, body: `{"message":"bad gateway"}`},
		{status: http.StatusCreated, body: mpApproved},
	}}

	err := scriptedProvider(seller, wallet, rt).Checkout(context.Background(), intent, json.RawMessage(cardCheckoutData))
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	if len(rt.keys) != 3 {
		t.Fatalf("want 3 attempts, got %d", len(rt.keys))
	}
	for _, k := range rt.keys {
		if k != intent.ID.String() {
			t.Fatalf("every attempt must send the intent's key %s, got %v", intent.ID, rt.keys)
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
	rt := &scriptedRoundTripper{steps: []scriptStep{
		{status: http.StatusBadRequest, body: `{"message":"invalid card token","cause":[{"code":"2006"}]}`},
	}}

	err := scriptedProvider(seller, wallet, rt).Checkout(context.Background(), testIntent(wallet.ID, seller.ID), json.RawMessage(cardCheckoutData))
	if err == nil {
		t.Fatal("want the 4xx as an error")
	}
	if len(rt.keys) != 1 {
		t.Fatalf("a 4xx must not be retried, got %d attempts", len(rt.keys))
	}
}

// The attempts are bounded: a provider that keeps failing surfaces the error.
func TestCheckout_StopsAfterTheLastAttempt(t *testing.T) {
	fastRetries(t)
	wallet := &models.Wallet{ID: uuid.New()}
	seller := testSeller(wallet.ID)
	rt := &scriptedRoundTripper{steps: []scriptStep{{err: errors.New("connection reset")}}}

	err := scriptedProvider(seller, wallet, rt).Checkout(context.Background(), testIntent(wallet.ID, seller.ID), json.RawMessage(cardCheckoutData))
	if err == nil {
		t.Fatal("want an error after the last attempt")
	}
	if len(rt.keys) != mpWriteAttempts {
		t.Fatalf("want %d attempts, got %d", mpWriteAttempts, len(rt.keys))
	}
}

// A refund's key is the intent's refund key, the same on every call.
func TestRefund_SendsTheIntentRefundKey(t *testing.T) {
	fastRetries(t)
	wallet := &models.Wallet{ID: uuid.New()}
	seller := testSeller(wallet.ID)
	intent := refundTestIntent(wallet.ID)
	rt := &scriptedRoundTripper{steps: []scriptStep{
		{err: context.DeadlineExceeded},
		{status: http.StatusCreated, body: `{"id": 42, "status": "approved", "amount": 10.5}`},
	}}

	err := scriptedProvider(seller, wallet, rt).Refund(context.Background(), intent)
	if err != nil {
		t.Fatalf("Refund: %v", err)
	}
	want := intent.ID.String() + "-refund"
	if len(rt.keys) != 2 || rt.keys[0] != want || rt.keys[1] != want {
		t.Fatalf("want two attempts with key %q, got %v", want, rt.keys)
	}
}
