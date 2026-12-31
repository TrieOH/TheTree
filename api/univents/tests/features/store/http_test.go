package store_test

import (
	"net/http"
	"testing"
	"uuid"

	"univents/internal/testsetup/api"
	"univents/models"
)

func TestListingTheStock(t *testing.T) {
	f := api.New(t)
	s, ana := f.Store(), f.Person()
	unlimited := f.Product(s.Owner, s.Edition, 100, nil)
	_, workshop := f.Program(s.Owner, s.Edition, models.ProgramKindActivity, new(5))
	f.Buy(ana, s.Edition, api.ForTicket(s.Ticket, ana.Email), api.ForProduct(s.Shirt, 2), api.ForProduct(unlimited, 9))

	stock := map[string]string{}
	left := map[string]*int{}
	for _, item := range f.Call(http.MethodGet, api.Path("editions", s.Edition.ID, "/store/stock"), nil).Read[struct{ Items []models.StoreStockItem }](http.StatusOK).Items {
		stock[item.ID.String()], left[item.ID.String()] = item.ItemType, item.Stock
	}
	for id, want := range map[string]struct {
		kind string
		left int // -1 is no limit
	}{
		s.Ticket.ID.String(): {"ticket", 9}, s.Shirt.ID.String(): {"product", 3}, unlimited.ID.String(): {"product", -1}, workshop.ID.String(): {"program_occurrence", 5},
	} {
		if got := left[id]; stock[id] != want.kind || (got == nil) != (want.left < 0) || got != nil && *got != want.left {
			t.Errorf("a %q has %v left, want a %s with %d", stock[id], got, want.kind, want.left)
		}
	}
	if len(stock) != 4 {
		t.Errorf("listed %v, want 4", stock)
	}
	f.Call(http.MethodGet, api.Path("editions", uuid.New(), "/store/stock"), nil).Problem(http.StatusNotFound, "not-found")
}
