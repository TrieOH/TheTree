package checkouts_test

import (
	"net/http"
	"testing"

	"univents/internal/testsetup/api"
	"univents/models"

	payssage "sdk/payssage"
)

// The organizer asks for a refund. The purchase only changes once Payssage says
// it was paid back.
func TestRefunding(t *testing.T) {
	f := api.New(t)
	s, ana := f.Store(), f.Person()
	bought := f.Buy(ana, s.Edition, api.ForTicket(s.Ticket, ana.Email))
	intent, path := *bought.PayssageIntentID, api.Path("purchases", bought.PurchaseID, "/refund")
	s.Owner.Call(http.MethodPost, path, nil).Problem(http.StatusConflict, "purchase-status")
	f.Paid(bought.PurchaseID)
	ana.Call(http.MethodPost, path, nil).Problem(http.StatusForbidden, "insufficient-role")

	refund := func(want int) {
		t.Helper()
		if got := s.Owner.Call(http.MethodPost, path, nil).Read[models.PurchaseView](http.StatusOK); got.Status != models.PurchaseStatusApproved {
			t.Errorf("the purchase is %s, want it approved until it's paid back", got.Status)
		}
		if n := len(f.Payssage.Refunds(intent)); n != want {
			t.Errorf("%d refunds, want %d", n, want)
		}
	}
	refund(1)
	refund(1) // a double click pays back once
	f.Payssage.EndRefunds(intent, payssage.RefundStatusFailed)
	refund(2) // one that failed can be tried again

	f.Exec(`UPDATE purchases SET status = 'refunded'`)
	s.Owner.Call(http.MethodPost, path, nil).Problem(http.StatusConflict, "already-refunded")
}

func TestListingAnEditionsPurchases(t *testing.T) {
	f := api.New(t)
	s, ana := f.Store(), f.Person()
	bought := f.Buy(ana, s.Edition, api.ForTicket(s.Ticket, ana.Email), api.ForProduct(s.Shirt, 1))
	path := api.Path("editions", s.Edition.ID, "/purchases")
	got := s.Owner.Call(http.MethodGet, path, nil).Read[struct{ Items []models.PurchaseView }](http.StatusOK).Items
	if len(got) != 1 || got[0].PurchaseID != bought.PurchaseID || len(got[0].Items) != 2 {
		t.Errorf("listed %+v", got)
	}
	ana.Call(http.MethodGet, path, nil).Problem(http.StatusForbidden, "insufficient-role")
}
