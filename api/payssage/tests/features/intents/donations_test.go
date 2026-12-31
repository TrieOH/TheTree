package intents_test

import (
	"net/http"
	"testing"

	"payssage/internal/testsetup/api"
	"payssage/models"
)

func TestDonations(t *testing.T) {
	w := api.New(t)
	s := w.NewShop() // with a fee of 5%
	give := api.NewCard(s.Seller, "gift-1", "card-1")
	give["donation"] = true
	path := "/wallets/" + s.Wallet + "/intents"
	w.Call("POST", path, give).Problem(http.StatusConflict, "donations-off")

	w.Call("PATCH", "/wallets/"+s.Wallet+"/settings", api.Object{"donations_allowed": true}).Is(http.StatusOK)
	gift := w.Checkout(s, give)
	if !gift.Donation || gift.FeeCents != 0 || *gift.FeeBps != 0 || gift.Status != models.IntentStatusSucceeded {
		t.Errorf("donation = %+v, want it paid with no cut", gift)
	}
	if sale := w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-2")); sale.Donation || sale.FeeCents == 0 {
		t.Errorf("sale = %+v, want its cut", sale)
	}
	// The same reference can't turn from one into the other.
	w.Call("POST", path, api.NewCard(s.Seller, "gift-1", "card-3")).Problem(http.StatusConflict, "external-id-in-use")
	w.Call("POST", "/intents/"+gift.ID.String()+"/refunds", api.Object{"idempotency_key": "all"}).Is(http.StatusCreated)
}
