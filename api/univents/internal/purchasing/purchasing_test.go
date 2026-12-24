package purchasing_test

import (
	"context"
	"slices"
	"testing"
	"uuid"

	"univents/internal/purchasing"
	"univents/internal/sqlc"
	"univents/internal/testseed"
	"univents/models"
)

// stock is an edition's availability, by item.
func stock(t *testing.T, w *testseed.World, edition *models.Edition) map[uuid.UUID]models.ItemAvailability {
	t.Helper()
	list, err := purchasing.Availability(context.Background(), w.DB, edition.ID)
	if err != nil {
		t.Fatalf("Availability: %v", err)
	}
	out := make(map[uuid.UUID]models.ItemAvailability, len(list))
	for _, a := range list {
		out[a.ItemID] = a
	}
	return out
}

// TestAvailability pins the split-3 stock semantics: available = base -
// reserved, nil base = unlimited. Reserved counts purchase_items of pending
// AND approved purchases; expired ones free the stock.
func TestAvailability(t *testing.T) {
	w := testseed.New(t)
	store := w.Store()
	unlimited := w.Ticket(store.Edition, 0, nil)
	occurrence := w.Occurrence(w.Program(store.Edition, models.ProgramKindActivity), new(3))

	check := func(id uuid.UUID, base int, reserved int64) {
		t.Helper()
		a, ok := stock(t, w, store.Edition)[id]
		if !ok || a.BaseQuantity == nil || *a.BaseQuantity != base || a.ReservedQuantity != reserved {
			t.Fatalf("availability = %+v, want %d of %d reserved", a, reserved, base)
		}
	}
	check(store.Ticket.ID, 10, 0)
	check(store.Variant.ID, 5, 0)
	check(occurrence.ID, 3, 0)
	if a := stock(t, w, store.Edition)[unlimited.ID]; a.BaseQuantity != nil {
		t.Fatalf("unlimited ticket base = %v, want nil", *a.BaseQuantity)
	}

	pending := w.Order(store, models.PurchaseStatusPending)
	w.Order(store, models.PurchaseStatusApproved)
	check(store.Ticket.ID, 10, 2)
	check(store.Variant.ID, 5, 2)

	w.Exec("UPDATE purchases SET status = 'expired' WHERE id = $1", pending.Purchase.ID)
	check(store.Ticket.ID, 10, 1)
}

// TestShort pins what checkout refuses: the demand of every line for an item
// is summed, an unlimited one is never short, and one the edition doesn't
// have always is.
func TestShort(t *testing.T) {
	w := testseed.New(t)
	store := w.Store() // 10 tickets, 5 of the product
	unlimited := w.Ticket(store.Edition, 0, nil)
	foreign := uuid.New()

	line := func(id uuid.UUID, quantity int) purchasing.Line {
		return purchasing.Line{ItemID: id, Quantity: quantity}
	}
	for name, tc := range map[string]struct {
		lines []purchasing.Line
		want  []uuid.UUID
	}{
		"exactly the stock":      {[]purchasing.Line{line(store.Variant.ID, 5), line(store.Ticket.ID, 10)}, nil},
		"summed over the lines":  {[]purchasing.Line{line(store.Variant.ID, 3), line(store.Variant.ID, 3)}, []uuid.UUID{store.Variant.ID}},
		"unlimited":              {[]purchasing.Line{line(unlimited.ID, 1000)}, nil},
		"not in the edition":     {[]purchasing.Line{line(foreign, 1)}, []uuid.UUID{foreign}},
		"in the order asked for": {[]purchasing.Line{line(store.Variant.ID, 6), line(store.Ticket.ID, 11)}, []uuid.UUID{store.Variant.ID, store.Ticket.ID}},
	} {
		got, err := purchasing.Short(context.Background(), w.DB, store.Edition.ID, tc.lines)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: short = %v, want %v", name, got, tc.want)
		}
	}
}

// TestProgramPurchaseItemRefused pins that programs aren't sold: the
// database refuses a program_occurrence purchase line.
func TestProgramPurchaseItemRefused(t *testing.T) {
	w := testseed.New(t)
	purchase := w.Purchase(w.Edition(w.Event()), models.PurchaseStatusPending)
	_, err := w.DB.CreatePurchaseItems(context.Background(), sqlc.CreatePurchaseItemsParams{
		PurchaseID: purchase.ID, ItemTypes: []string{string(models.PurchaseItemTypeProgramOccurrence)}, ItemIds: []uuid.UUID{uuid.New()},
		Quantities: []int{1}, UnitPriceCents: []int64{0}, RegistrationIds: make([]uuid.UUID, 1), ProductPurchaseIds: make([]uuid.UUID, 1),
	})
	if err == nil {
		t.Fatal("program_occurrence purchase item was stored; want the type check to refuse it")
	}
}
