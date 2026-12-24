package purchases_test

import (
	"context"
	"testing"
	"uuid"

	purchases "univents/internal/features/purchases"
	"univents/internal/testseed"
	"univents/models"
)

func list(t *testing.T, w *testseed.World, userID uuid.UUID) []models.PurchaseView {
	t.Helper()
	got, err := purchases.New(purchases.Deps{DB: w.DB}).ListMyPurchases(context.Background(), testseed.Person(userID))
	if err != nil {
		t.Fatalf("ListMyPurchases: %v", err)
	}
	return got
}

// TestListMyPurchases_OnlyOwnNewestFirst pins the core contract: the caller
// sees exactly their own purchases, whatever their status, newest first, each
// with its items.
func TestListMyPurchases_OnlyOwnNewestFirst(t *testing.T) {
	w := testseed.New(t)
	store := w.Store()
	owner := uuid.New()
	older := w.Order(store, models.PurchaseStatusExpired, testseed.By(owner))
	w.Order(store, models.PurchaseStatusPending) // someone else's
	newer := w.Order(store, models.PurchaseStatusApproved, testseed.By(owner))

	got := list(t, w, owner)
	if len(got) != 2 {
		t.Fatalf("purchases = %d, want 2 (only the owner's)", len(got))
	}
	for i, want := range []testseed.Order{newer, older} {
		if got[i].PurchaseID != want.Purchase.ID || got[i].Status != want.Purchase.Status {
			t.Fatalf("purchase %d = %s (%s), want %s (%s)", i, got[i].PurchaseID, got[i].Status, want.Purchase.ID, want.Purchase.Status)
		}
		items := map[models.PurchaseItemType]uuid.UUID{}
		for _, item := range got[i].Items {
			items[item.ItemType] = item.ItemID
		}
		if len(items) != 2 || items[models.PurchaseItemTypeTicket] != store.Ticket.ID || items[models.PurchaseItemTypeProduct] != store.Variant.ID {
			t.Fatalf("purchase %d items = %+v, want its ticket and product", i, got[i].Items)
		}
	}
}

// TestListMyPurchases_Empty pins the no-history case: a fresh user gets an
// empty (non-nil) list — the handler marshals it as `[]`, never `null`.
func TestListMyPurchases_Empty(t *testing.T) {
	if got := list(t, testseed.New(t), uuid.New()); got == nil || len(got) != 0 {
		t.Fatalf("purchases = %#v, want empty non-nil list", got)
	}
}
