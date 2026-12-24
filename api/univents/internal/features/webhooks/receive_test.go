package webhooks_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"testing"
	"uuid"

	webhooks "univents/internal/features/webhooks"
	"univents/internal/jobs"
	"univents/internal/testseed"
	"univents/models"
)

const testSecret = "webhook-test-secret" //nolint:gosec // test-only shared secret, not a credential

func newOps(w *testseed.World) *webhooks.Operations {
	return webhooks.New(webhooks.Deps{DB: w.DB, Badges: w.Badges, Changes: w.Changes, Jobs: w.Jobs, Tx: w.Tx, Secret: testSecret})
}

// sign reproduces payssage's X-Payssage-Signature over the raw body.
func sign(body []byte) string {
	mac := hmac.New(sha256.New, []byte(testSecret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

// receive delivers a signed event about an order's intent.
func receive(t *testing.T, w *testseed.World, order testseed.Order, eventType string, reason *string) {
	t.Helper()
	err := newOps(w).Receive(context.Background(), input(*order.Purchase.PayssageIntentID, eventType, reason))
	if err != nil {
		t.Fatalf("Receive %s: %v", eventType, err)
	}
}

func input(intentID uuid.UUID, eventType string, reason *string) webhooks.ReceiveInput {
	body := []byte(`{"event":"ok"}`)
	return webhooks.ReceiveInput{IntentID: intentID, EventType: eventType, RawBody: body, Signature: sign(body), StatusReason: reason}
}

// wantStatuses checks an order's purchase, and what it bought.
func wantStatuses(t *testing.T, w *testseed.World, order testseed.Order, purchase, registration, product string) {
	t.Helper()
	got := []string{
		w.StatusOf("purchases", order.Purchase.ID),
		w.StatusOf("registrations", order.Registration.ID),
		w.StatusOf("product_purchases", order.Product.ID),
	}
	if want := []string{purchase, registration, product}; !slices.Equal(got, want) {
		t.Fatalf("purchase, registration, product = %v, want %v", got, want)
	}
}

// badge is the status of the badge an order's ticket gave, "" without one.
func badge(w *testseed.World, order testseed.Order) string {
	return testseed.Read[string](w, "SELECT coalesce((SELECT status FROM badge_emissions WHERE registration_id = $1), '')", order.Registration.ID)
}

// change mirrors the notifier payload schema (split 6): kind stock or
// purchase.
type change struct {
	Kind       string      `json:"kind"`
	EditionID  uuid.UUID   `json:"edition_id"`
	ItemIDs    []uuid.UUID `json:"item_ids"`
	PurchaseID uuid.UUID   `json:"purchase_id"`
	Status     string      `json:"status"`
}

// wantPublished checks what the hub and the relay were told: the order's
// stock changed and, unless status is "", the status its purchase reached.
func wantPublished(t *testing.T, w *testseed.World, order testseed.Order, status string) {
	t.Helper()
	published := w.Published()
	got := make([]change, 0, len(published))
	for _, payload := range published {
		var c change
		err := json.Unmarshal([]byte(payload), &c)
		if err != nil {
			t.Fatalf("bad payload %q: %v", payload, err)
		}
		got = append(got, c)
	}
	want := []change{{Kind: "stock", EditionID: order.Purchase.EditionID, ItemIDs: []uuid.UUID{order.Items[0].ItemID, order.Items[1].ItemID}}}
	if status != "" {
		want = append(want, change{Kind: "purchase", EditionID: order.Purchase.EditionID, PurchaseID: order.Purchase.ID, Status: status})
	}
	if !slices.EqualFunc(got, want, func(a, b change) bool {
		return a.Kind == b.Kind && a.EditionID == b.EditionID && slices.Equal(a.ItemIDs, b.ItemIDs) && a.PurchaseID == b.PurchaseID && a.Status == b.Status
	}) {
		t.Fatalf("published %+v, want %+v", got, want)
	}
}

func wantNothingPublished(t *testing.T, w *testseed.World) {
	t.Helper()
	if got := w.Published(); len(got) != 0 {
		t.Fatalf("published %v, want nothing", got)
	}
}

func TestReceive_RejectsBadSignature(t *testing.T) {
	// No correlation attempt happens before verification: a query would fail
	// with a 500.
	w := testseed.Broken(t, errors.New("queried before verifying"))
	in := input(uuid.New(), "payment.succeeded", nil)
	in.Signature = "deadbeef"

	err := newOps(w).Receive(context.Background(), in)
	if err == nil || statusOf(err) != http.StatusBadRequest {
		t.Fatalf("want bad request, got %v", err)
	}
}

// TestReceive_Approve pins the approve path: pending→approved, what was
// bought confirmed, the badge emitted, and the hub and the relay told.
func TestReceive_Approve(t *testing.T) {
	w := testseed.New(t)
	order := w.Order(w.Store(), models.PurchaseStatusPending)

	receive(t, w, order, "payment.succeeded", nil)

	wantStatuses(t, w, order, "approved", "confirmed", "confirmed")
	if got := badge(w, order); got != "active" {
		t.Fatalf("badge = %q, want active", got)
	}
	wantPublished(t, w, order, "approved")
	// Account holders never get the gift email.
	if got := testseed.Enqueued[jobs.SendGiftEmailArgs](w); len(got) != 0 {
		t.Fatalf("gift emails = %v, want none (attendee has an account)", got)
	}
}

// TestReceive_ApproveGiftEmailOnly pins the gifted-ticket email trigger:
// approving a purchase whose ticket attendee has no account yet (email-only
// gift) confirms the registration, defers the badge, and enqueues
// gifts.send_email in the same tx.
func TestReceive_ApproveGiftEmailOnly(t *testing.T) {
	w := testseed.New(t)
	order := w.Order(w.Store(), models.PurchaseStatusPending)
	w.Exec("UPDATE registrations SET attendee_user_id = NULL WHERE id = $1", order.Registration.ID)

	receive(t, w, order, "payment.succeeded", nil)

	wantStatuses(t, w, order, "approved", "confirmed", "confirmed")
	// The badge is emitted when the recipient claims the ticket.
	if got := badge(w, order); got != "" {
		t.Fatalf("badge = %q, want none (no profile to attach it to)", got)
	}
	want := []jobs.SendGiftEmailArgs{{RegistrationID: order.Registration.ID}}
	if got := testseed.Enqueued[jobs.SendGiftEmailArgs](w); !slices.Equal(got, want) {
		t.Fatalf("gift emails = %v, want %v", got, want)
	}
}

// TestReceive_DuplicateDeliveryIsNoOp pins idempotency: a second delivery
// finds the purchase already approved, and nothing happens again.
func TestReceive_DuplicateDeliveryIsNoOp(t *testing.T) {
	w := testseed.New(t)
	order := w.Order(w.Store(), models.PurchaseStatusPending)

	receive(t, w, order, "payment.succeeded", nil)
	receive(t, w, order, "payment.succeeded", nil)

	wantStatuses(t, w, order, "approved", "confirmed", "confirmed")
	wantPublished(t, w, order, "approved") // by the first delivery only
	if got := testseed.Enqueued[jobs.SendBadgeEmailArgs](w); len(got) != 1 {
		t.Fatalf("badge emits = %d, want 1", len(got))
	}
}

// TestReceive_ConcurrentDeliveryIsNoOp pins the guard in the update itself:
// both deliveries read a pending purchase, and the one that comes second
// changes nothing.
func TestReceive_ConcurrentDeliveryIsNoOp(t *testing.T) {
	first := testseed.New(t)
	order := first.Order(first.Store(), models.PurchaseStatusPending)
	interleaved := false
	second := first.Hook(func(sql string) error {
		if !interleaved && testseed.IsQuery(sql, "UpdatePurchaseStatusIf") {
			interleaved = true
			first.Exec("UPDATE purchases SET status = 'approved' WHERE id = $1", order.Purchase.ID)
		}
		return nil
	})

	receive(t, second, order, "payment.rejected", new("high_risk"))

	wantStatuses(t, first, order, "approved", "pending", "pending")
	wantNothingPublished(t, second)
}

// TestReceive_CardRace pins D3: a card's payment can settle before the
// checkout stores its intent, so a miss is looked up again a second later.
func TestReceive_CardRace(t *testing.T) {
	first := testseed.New(t)
	order := first.Order(first.Store(), models.PurchaseStatusPending)
	first.Exec("UPDATE purchases SET payssage_intent_id = NULL WHERE id = $1", order.Purchase.ID)

	lookups := 0
	w := first.Hook(func(sql string) error {
		if !testseed.IsQuery(sql, "GetPurchaseByIntentID") {
			return nil
		}
		lookups++
		if lookups == 2 { // the checkout commits while the webhook waits
			first.Exec("UPDATE purchases SET payssage_intent_id = $2 WHERE id = $1", order.Purchase.ID, order.Purchase.PayssageIntentID)
		}
		return nil
	})
	receive(t, w, order, "payment.succeeded", nil)

	wantStatuses(t, w, order, "approved", "confirmed", "confirmed")
}

func TestReceive_CardRaceStillMissingReturnsNon2xx(t *testing.T) {
	err := newOps(testseed.New(t)).Receive(context.Background(), input(uuid.New(), "payment.succeeded", nil))
	if err == nil || statusOf(err) != http.StatusInternalServerError {
		t.Fatalf("want internal (non-2xx → payssage retries), got %v", err)
	}
}

func TestReceive_LateApprovalHonoredWithFullStock(t *testing.T) {
	w := testseed.New(t)
	order := w.Order(w.Store(), models.PurchaseStatusExpired)

	receive(t, w, order, "payment.approved", nil)

	wantStatuses(t, w, order, "approved", "confirmed", "confirmed")
	if got := badge(w, order); got != "active" {
		t.Fatalf("badge = %q, want active", got)
	}
	wantPublished(t, w, order, "approved")
}

// TestReceive_LateApprovalWithoutStockDefersRefund pins D1: the purchase
// stays expired with the reason set; no approval, no badge.
func TestReceive_LateApprovalWithoutStockDefersRefund(t *testing.T) {
	w := testseed.New(t)
	store := w.Store()
	order := w.Order(store, models.PurchaseStatusExpired)
	w.Order(store, models.PurchaseStatusApproved) // took the last one
	w.Exec("UPDATE product_variants SET stock = 1 WHERE id = $1", store.Variant.ID)

	receive(t, w, order, "payment.succeeded", nil)

	wantStatuses(t, w, order, "expired", "expired", "expired")
	reason := testseed.Read[string](w, "SELECT coalesce(status_reason, '') FROM purchases WHERE id = $1", order.Purchase.ID)
	if reason != "refunded_after_expiry" {
		t.Fatalf("status_reason = %q, want refunded_after_expiry", reason)
	}
	if got := badge(w, order); got != "" {
		t.Fatalf("badge = %q, want none", got)
	}
	wantPublished(t, w, order, "expired")
}

// TestReceive_FailureCancelsPendingPurchase pins the failures: each lands on
// its own status with the provider's reason, and frees what was reserved.
func TestReceive_FailureCancelsPendingPurchase(t *testing.T) {
	for eventType, status := range map[string]string{
		"payment.failed": "failed", "payment.rejected": "rejected", "payment.cancelled": "cancelled",
	} {
		t.Run(status, func(t *testing.T) {
			w := testseed.New(t)
			order := w.Order(w.Store(), models.PurchaseStatusPending)

			receive(t, w, order, eventType, new("invalid_card"))

			wantStatuses(t, w, order, status, "cancelled", "cancelled")
			reason := testseed.Read[string](w, "SELECT coalesce(status_reason, '') FROM purchases WHERE id = $1", order.Purchase.ID)
			if reason != "invalid_card" {
				t.Fatalf("status_reason = %q, want invalid_card", reason)
			}
			if got := badge(w, order); got != "" {
				t.Fatalf("badge = %q, want none", got)
			}
			wantPublished(t, w, order, status)
		})
	}
}

// TestReceive_RefundEndToEnd drives the full refund path (refund plan slice
// 3): approve via payment.succeeded, then flip via payment.refunded —
// purchase → refunded, materialized rows → cancelled, badge revoked, stock
// NOTIFYed (no purchase event).
func TestReceive_RefundEndToEnd(t *testing.T) {
	w := testseed.New(t)
	order := w.Order(w.Store(), models.PurchaseStatusPending)
	receive(t, w, order, "payment.succeeded", nil)

	refunds := testseed.On(t, w.Pool) // publishes apart from the approval
	receive(t, refunds, order, "payment.refunded", nil)

	wantStatuses(t, w, order, "refunded", "cancelled", "cancelled")
	if got := badge(w, order); got != "revoked" {
		t.Fatalf("badge = %q, want revoked", got)
	}
	wantPublished(t, refunds, order, "")
}

// TestReceive_Ignored pins the events that change nothing: they are
// acknowledged, and nobody is told anything.
func TestReceive_Ignored(t *testing.T) {
	for name, tt := range map[string]struct {
		status    models.PurchaseStatus
		eventType string
	}{
		"approval of an approved purchase": {models.PurchaseStatusApproved, "payment.succeeded"},
		"approval of a refunded purchase":  {models.PurchaseStatusRefunded, "payment.succeeded"},
		"failure of an approved purchase":  {models.PurchaseStatusApproved, "payment.cancelled"},
		"refund of a pending purchase":     {models.PurchaseStatusPending, "payment.refunded"},
		"pending":                          {models.PurchaseStatusPending, "payment.pending"},
		"an event nobody knows":            {models.PurchaseStatusPending, "payment.whatsapp"},
	} {
		t.Run(name, func(t *testing.T) {
			w := testseed.New(t)
			order := w.Order(w.Store(), tt.status)

			receive(t, w, order, tt.eventType, nil)

			wantStatuses(t, w, order, string(tt.status), string(order.Registration.Status), string(order.Product.Status))
			wantNothingPublished(t, w)
		})
	}
}
