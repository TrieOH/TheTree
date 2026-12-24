package payssage

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"
)

const refundEvent = `{"event_id":"01a2a586-f1e3-75bf-9e63-ab69a61336ec","event_type":"refund.succeeded","order_id":"order-1",
	"intent_id":"01a2a586-f1e6-73d1-afcc-20acaa872ece","sandbox":true,"payload":{"amount_cents":500,"status":"succeeded"}}`

func webhook(t *testing.T, body, secret string) *http.Request {
	t.Helper()
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/hook", strings.NewReader(body))
	r.Header.Set("X-Payssage-Signature", hex.EncodeToString(mac.Sum(nil)))
	return r
}

func TestParseWebhook(t *testing.T) {
	event, err := ParseWebhook(webhook(t, refundEvent, "s3cret"), "s3cret")
	if err != nil {
		t.Fatal(err)
	}
	refund, err := event.Refund()
	if err != nil || refund.AmountCents != 500 || *event.OrderID != "order-1" || !event.Sandbox {
		t.Errorf("event = %+v, refund = %+v, err = %v", event, refund, err)
	}
	_, err = event.Dispute()
	if err == nil {
		t.Error("a refund event gave a dispute")
	}
	if _, ok := event.PaymentStatus(); ok {
		t.Error("a refund event gave a payment status")
	}
	for name, secret := range map[string]string{"another secret": "other", "no secret": ""} {
		_, err = ParseWebhook(webhook(t, refundEvent, secret), map[string]string{"other": "s3cret"}[secret])
		if !errors.Is(err, ErrWebhookSignature) {
			t.Errorf("%s: err = %v, want ErrWebhookSignature", name, err)
		}
	}
}

type memory map[uuid.UUID]bool

func (m memory) Seen(_ context.Context, id uuid.UUID) (bool, error) { return m[id], nil }
func (m memory) MarkSeen(_ context.Context, id uuid.UUID) error     { m[id] = true; return nil }

// A failed event comes again and is handled then. After that it's a repeat.
func TestWebhookHandler(t *testing.T) {
	handled, broken := 0, true
	h := WebhookHandler("s3cret", memory{}, func(context.Context, *Event) error {
		if broken {
			return errors.New("database down")
		}
		handled++
		return nil
	})
	send := func(secret string) int {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, webhook(t, refundEvent, secret))
		return rec.Code
	}
	if got := send("forged"); got != http.StatusUnauthorized {
		t.Errorf("forged = %d, want 401", got)
	}
	if got := send("s3cret"); got != http.StatusInternalServerError {
		t.Errorf("failing = %d, want 500", got)
	}
	broken = false
	for range 2 {
		if got := send("s3cret"); got != http.StatusNoContent {
			t.Errorf("handled = %d, want 204", got)
		}
	}
	if handled != 1 {
		t.Errorf("handled %d times, want once", handled)
	}
}
