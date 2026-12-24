package checkouts_test

import (
	"context"
	"testing"
	"uuid"

	"net/http"

	"univents/internal/testseed"
	"univents/models"
)

// TestRefundPurchase_OwnerInitiatesRefund pins the organizer refund: owner
// refunds an approved purchase — payssage gets the call and the purchase
// stays approved (the payment.refunded webhook flips it, single writer).
func TestRefundPurchase_OwnerInitiatesRefund(t *testing.T) {
	ops, fs := newOps(t, nil)
	fx := fs.Store()
	purchase := fs.Order(fx, models.PurchaseStatusApproved).Purchase

	got, err := ops.RefundPurchase(testseed.As(fx.Event.OwnerID), purchase.ID)
	if err != nil {
		t.Fatalf("RefundPurchase: %v", err)
	}
	if got.Status != models.PurchaseStatusApproved {
		t.Fatalf("purchase status = %s, want approved (webhook flips)", got.Status)
	}
	if fs.refundCount() != 1 {
		t.Fatalf("payssage refunds = %d, want 1", fs.refundCount())
	}
	dbPurchase, err := fs.DB.GetPurchaseByID(context.Background(), purchase.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if dbPurchase.Status != models.PurchaseStatusApproved {
		t.Fatalf("db purchase status = %s, want approved", dbPurchase.Status)
	}
}

// TestRefundPurchase_Guards pins the status guards: already-refunded and
// non-approved purchases cannot be refunded; a stranger cannot refund at all.
func TestRefundPurchase_Guards(t *testing.T) {
	t.Run("already refunded", func(t *testing.T) {
		ops, fs := newOps(t, nil)
		fx := fs.Store()
		purchase := fs.Order(fx, models.PurchaseStatusRefunded).Purchase
		_, err := ops.RefundPurchase(testseed.As(fx.Event.OwnerID), purchase.ID)
		if statusOf(err) != http.StatusConflict {
			t.Fatalf("expected conflict for refunded purchase, got %v", err)
		}
	})
	t.Run("pending", func(t *testing.T) {
		ops, fs := newOps(t, nil)
		fx := fs.Store()
		purchase := fs.Order(fx, models.PurchaseStatusPending).Purchase
		_, err := ops.RefundPurchase(testseed.As(fx.Event.OwnerID), purchase.ID)
		if statusOf(err) != http.StatusConflict {
			t.Fatalf("expected conflict for pending purchase, got %v", err)
		}
	})
	t.Run("stranger forbidden", func(t *testing.T) {
		ops, fs := newOps(t, nil)
		fx := fs.Store()
		purchase := fs.Order(fx, models.PurchaseStatusApproved).Purchase
		_, err := ops.RefundPurchase(testseed.As(uuid.New()), purchase.ID)
		if err == nil {
			t.Fatal("expected error for non-member")
		}
		if fs.refundCount() != 0 {
			t.Fatalf("payssage refunds = %d, want 0", fs.refundCount())
		}
	})
}

// TestListEditionPurchases_OwnerSeesPurchases pins the organizer orders read:
// the owner sees the edition's purchases with their items; a stranger gets a
// forbidden/not-found error and sees nothing.
func TestListEditionPurchases_OwnerSeesPurchases(t *testing.T) {
	ops, fs := newOps(t, nil)
	fx := fs.Store()
	order := fs.Order(fx, models.PurchaseStatusApproved)

	rows, err := ops.ListEditionPurchases(testseed.As(fx.Event.OwnerID), fx.Edition.ID)
	if err != nil {
		t.Fatalf("ListEditionPurchases: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("purchases = %d, want 1", len(rows))
	}
	if rows[0].PurchaseID != order.Purchase.ID {
		t.Fatalf("purchase id = %s, want %s", rows[0].PurchaseID, order.Purchase.ID)
	}
	if len(rows[0].Items) != len(order.Items) {
		t.Fatalf("items = %d, want %d", len(rows[0].Items), len(order.Items))
	}
}

func TestListEditionPurchases_StrangerForbidden(t *testing.T) {
	ops, fs := newOps(t, nil)
	fx := fs.Store()
	fs.Order(fx, models.PurchaseStatusApproved)

	_, err := ops.ListEditionPurchases(testseed.As(uuid.New()), fx.Edition.ID)
	if err == nil {
		t.Fatal("expected error for non-member")
	}
}
