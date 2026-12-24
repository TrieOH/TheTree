package checkouts_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"net/http"

	"github.com/ovechkin-dm/mockio/v2/mock"

	"univents/internal/testseed"
	"univents/models"

	"sdk/payssage"
)

// answer is one GetIntent result.
type answer struct {
	intent *payssage.Intent
	err    error
}

func succeeded() answer {
	return answer{intent: &payssage.Intent{Status: payssage.IntentStatusSucceeded}}
}

func failed(msg string) answer { return answer{err: errors.New(msg)} }

// answering makes Payssage's GetIntent give answers in turn, the last
// repeating, so tests can simulate transient failures (fail twice, succeed on
// the third) and persistent failure.
func answering(s *seams, answers ...answer) {
	stub := mock.When(s.payssage.GetIntent(mock.AnyContext(), mock.Any[uuid.UUID]()))
	for _, a := range answers {
		stub = stub.ThenReturn(a.intent, a.err)
	}
}

func verifyGetIntentCalls(s *seams, n int) {
	_, _ = mock.Verify(s.payssage, mock.Times(n)).GetIntent(mock.AnyContext(), mock.Any[uuid.UUID]())
}

func TestGet_OwnerSeesFullState(t *testing.T) {
	ops, fs := newOps(t, nil)
	answering(fs, succeeded())
	purchaserID := uuid.New()
	order := fs.Order(fs.Store(), models.PurchaseStatusPending, testseed.By(purchaserID))

	resume, err := ops.GetCheckout(context.Background(), testseed.Person(purchaserID), order.Purchase.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	if resume.PurchaseID != order.Purchase.ID {
		t.Fatalf("purchase id = %s, want %s", resume.PurchaseID, order.Purchase.ID)
	}
	if resume.Status != models.PurchaseStatusPending {
		t.Fatalf("status = %s, want pending", resume.Status)
	}
	if resume.TotalCents != 6000 || resume.Currency != "BRL" {
		t.Fatalf("total/currency = %d %s, want 6000 BRL", resume.TotalCents, resume.Currency)
	}
	if resume.PayssageIntentID == nil || *resume.PayssageIntentID != *order.Purchase.PayssageIntentID {
		t.Fatalf("intent id = %v, want %s", resume.PayssageIntentID, order.Purchase.PayssageIntentID)
	}

	if len(resume.Items) != len(order.Items) {
		t.Fatalf("items = %d, want %d", len(resume.Items), len(order.Items))
	}
	for i, item := range resume.Items {
		want := order.Items[i]
		if item.ItemType != want.ItemType || item.ItemID != want.ItemID ||
			item.Quantity != want.Quantity || item.UnitPriceCents != want.UnitPriceCents {
			t.Fatalf("item %d = %+v, want %+v", i, item, want)
		}
	}

	if resume.IntentStatus == nil || *resume.IntentStatus != string(payssage.IntentStatusSucceeded) {
		t.Fatalf("intent_status = %v, want succeeded", resume.IntentStatus)
	}
}

func TestGet_NonOwnerIsNotFound(t *testing.T) {
	ops, fs := newOps(t, nil)
	answering(fs, succeeded())
	order := fs.Order(fs.Store(), models.PurchaseStatusPending)

	// A different authenticated user must not see the purchase — 404 (no
	// existence leak), never 403.
	_, err := ops.GetCheckout(context.Background(), testseed.Person(uuid.New()), order.Purchase.ID)
	if err == nil {
		t.Fatal("Get: expected error for non-owner, got nil")
	}
	if statusOf(err) != http.StatusNotFound {
		t.Fatalf("Get: error = %v, want NOT_FOUND", err)
	}
}

func TestGet_UnknownPurchaseIsNotFound(t *testing.T) {
	ops, fs := newOps(t, nil)
	answering(fs, succeeded())
	_, err := ops.GetCheckout(context.Background(), testseed.Person(uuid.New()), uuid.New())
	if err == nil || statusOf(err) != http.StatusNotFound {
		t.Fatalf("Get: err = %v, want NOT_FOUND", err)
	}
}

// TestGet_IntentFetchRetry pins the retry budget: transient failures (two
// misses) still surface the intent status on the third attempt, and the
// intent seam is called exactly 3 times.
func TestGet_IntentFetchRetry(t *testing.T) {
	ops, fs := newOps(t, nil)
	answering(fs,
		failed("payssage temporarily unavailable"),
		failed("payssage temporarily unavailable"),
		succeeded(),
	)
	purchaserID := uuid.New()
	order := fs.Order(fs.Store(), models.PurchaseStatusPending, testseed.By(purchaserID))

	resume, err := ops.GetCheckout(context.Background(), testseed.Person(purchaserID), order.Purchase.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if resume.IntentStatus == nil || *resume.IntentStatus != string(payssage.IntentStatusSucceeded) {
		t.Fatalf("intent_status = %v, want succeeded after retries", resume.IntentStatus)
	}
	verifyGetIntentCalls(fs, 3)
}

// TestGet_IntentFetchDegrades pins the graceful-degrade path: when the
// intent never resolves, the resume still returns the purchase's own state
// (source of truth) with a nil intent_status — no error, no 500.
func TestGet_IntentFetchDegrades(t *testing.T) {
	ops, fs := newOps(t, nil)
	answering(fs, failed("payssage unreachable"))
	purchaserID := uuid.New()
	order := fs.Order(fs.Store(), models.PurchaseStatusPending, testseed.By(purchaserID))

	resume, err := ops.GetCheckout(context.Background(), testseed.Person(purchaserID), order.Purchase.ID)
	if err != nil {
		t.Fatalf("Get: %v (must degrade, not fail)", err)
	}
	if resume.IntentStatus != nil {
		t.Fatalf("intent_status = %v, want nil (degraded)", resume.IntentStatus)
	}
	verifyGetIntentCalls(fs, 3)
}

// TestGet_NoIntentFetchWhenNotPending pins the fetch guard: the intent is
// only consulted when the purchase is pending — an approved purchase never
// touches Payssage on resume.
func TestGet_NoIntentFetchWhenNotPending(t *testing.T) {
	ops, fs := newOps(t, nil)
	answering(fs, succeeded())
	purchaserID := uuid.New()
	order := fs.Order(fs.Store(), models.PurchaseStatusApproved, testseed.By(purchaserID))

	resume, err := ops.GetCheckout(context.Background(), testseed.Person(purchaserID), order.Purchase.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if resume.IntentStatus != nil {
		t.Fatalf("intent_status = %v, want nil (not pending)", resume.IntentStatus)
	}
	verifyGetIntentCalls(fs, 0)
}

// TestGet_NoIntentFetchWithoutIntent pins the free-order case: a pending
// purchase without a Payssage intent (total 0, split 7) has nothing to
// fetch.
func TestGet_NoIntentFetchWithoutIntent(t *testing.T) {
	ops, fs := newOps(t, nil)
	answering(fs, succeeded())
	purchaserID := uuid.New()
	order := fs.Order(fs.Store(), models.PurchaseStatusPending, testseed.By(purchaserID), testseed.WithoutIntent)

	resume, err := ops.GetCheckout(context.Background(), testseed.Person(purchaserID), order.Purchase.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if resume.IntentStatus != nil {
		t.Fatalf("intent_status = %v, want nil (no intent)", resume.IntentStatus)
	}
	verifyGetIntentCalls(fs, 0)
}
