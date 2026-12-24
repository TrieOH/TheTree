package app

import (
	"net/http"
	"testing"

	"payssage/models"
)

func TestDonations(t *testing.T) {
	w := newWorld(t)
	s := w.newShop() // with a fee of 5%
	give := newCard(s.seller, "gift-1", "card-1")
	give["donation"] = true
	path := "/wallets/" + s.wallet + "/intents"
	w.call("POST", path, give).problem(http.StatusConflict, "donations-off")

	w.call("PATCH", "/wallets/"+s.wallet+"/settings", object{"donations_allowed": true}).is(http.StatusOK)
	gift := w.checkout(s, give)
	if !gift.Donation || gift.FeeCents != 0 || *gift.FeeBps != 0 || gift.Status != models.IntentStatusSucceeded {
		t.Errorf("donation = %+v, want it paid with no cut", gift)
	}
	if sale := w.checkout(s, newCard(s.seller, "order-1", "card-2")); sale.Donation || sale.FeeCents == 0 {
		t.Errorf("sale = %+v, want its cut", sale)
	}
	// The same reference can't turn from one into the other.
	w.call("POST", path, newCard(s.seller, "gift-1", "card-3")).problem(http.StatusConflict, "external-id-in-use")
	w.call("POST", "/intents/"+gift.ID.String()+"/refunds", object{"idempotency_key": "all"}).is(http.StatusCreated)
}
