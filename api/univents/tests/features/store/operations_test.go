package store_test

import (
	"context"
	"testing"
	"uuid"

	store "univents/internal/features/store"
	"univents/internal/testsetup"
	"univents/models"

	"github.com/ovechkin-dm/mockio/v2/mock"
)

// newStore wires the store on an edition selling ten tickets, three of them
// sold, a product without a limit and an activity with room for five.
func newStore(t *testing.T) (*store.Operations, fixture) {
	t.Helper()
	w := testsetup.New(t)
	fx := fixture{World: w, edition: w.Edition(w.Event())}
	fx.ticket = w.Ticket(fx.edition, 1000, new(10))
	fx.variant = w.Variant(fx.edition, 5000, nil)
	fx.occurrence = w.Occurrence(w.Program(fx.edition, models.ProgramKindActivity), new(5))
	fx.sell(3)

	return store.New(store.Deps{DB: w.DB, Notifier: mock.Mock[store.Notifier](mock.NewMockController(t))}), fx
}

type fixture struct {
	*testsetup.World

	edition    *models.Edition
	ticket     *models.TicketType
	variant    *models.ProductVariant
	occurrence *models.ProgramOccurrence
}

func (fx fixture) sell(tickets int) {
	fx.Items(fx.Purchase(fx.edition, models.PurchaseStatusApproved),
		models.PurchaseItem{ItemType: models.PurchaseItemTypeTicket, ItemID: fx.ticket.ID, Quantity: tickets})
}

// wantStock checks a stock listing against what newStore sells.
func wantStock(t *testing.T, fx fixture, items []models.StoreStockItem) {
	t.Helper()
	if len(items) != 3 {
		t.Fatalf("items = %d, want 3", len(items))
	}
	byID := map[uuid.UUID]models.StoreStockItem{}
	for _, it := range items {
		byID[it.ID] = it
	}
	if s := byID[fx.ticket.ID]; s.ItemType != "ticket" || s.Stock == nil || *s.Stock != 7 {
		t.Fatalf("ticket = %+v, want ticket stock 7 (10-3)", s)
	}
	if s := byID[fx.variant.ID]; s.ItemType != "product" || s.Stock != nil {
		t.Fatalf("unlimited variant = %+v, want product stock null", s)
	}
	if s := byID[fx.occurrence.ID]; s.ItemType != "program_occurrence" || s.Stock == nil || *s.Stock != 5 {
		t.Fatalf("occurrence = %+v, want program_occurrence stock 5", s)
	}
}

func TestListEditionStoreStock(t *testing.T) {
	ops, fx := newStore(t)
	items, err := ops.ListEditionStoreStock(context.Background(), fx.edition.ID)
	if err != nil {
		t.Fatalf("ListEditionStoreStock: %v", err)
	}
	wantStock(t, fx, items)

	_, err = ops.ListEditionStoreStock(context.Background(), uuid.New())
	if err == nil {
		t.Fatal("unknown edition: want error, got nil")
	}
}
