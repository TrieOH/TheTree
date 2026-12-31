package checkouts_test

import (
	"context"
	"testing"
	"uuid"

	"sdk/payssage"
	"univents/internal/testsetup"
	"univents/models"

	"github.com/ovechkin-dm/mockio/v2/mock"
)

// answer is one GetIntent result.
type answer struct {
	intent *payssage.Intent
	err    error
}

func succeeded() answer {
	return answer{intent: &payssage.Intent{Status: payssage.IntentStatusSucceeded}}
}

// answering makes Payssage's GetIntent give answers in turn, the last
// repeating, so tests can simulate transient failures (fail twice, succeed on
// the third) and persistent failure.
func answering(s *seams, answers ...answer) {
	stub := mock.When(s.payssage.GetIntent(mock.AnyContext(), mock.Any[uuid.UUID]()))
	for _, a := range answers {
		stub = stub.ThenReturn(a.intent, a.err)
	}
}

func TestGet_OwnerSeesFullState(t *testing.T) {
	ops, fs := newOps(t, nil)
	answering(fs, succeeded())
	purchaserID := uuid.New()
	order := fs.Order(fs.Store(), models.PurchaseStatusPending, testsetup.By(purchaserID))

	resume, err := ops.GetCheckout(context.Background(), testsetup.Person(purchaserID), order.Purchase.ID)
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
