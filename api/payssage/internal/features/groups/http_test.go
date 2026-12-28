package groups_test

import (
	"net/http"
	"testing"
	"uuid"

	"payssage/internal/testsetup/api"
	"payssage/models"
)

func TestGroups(t *testing.T) {
	w := api.New(t)
	s := w.NewShop() // with a fee of 5%
	w.Call("PATCH", "/wallets/"+s.Wallet+"/settings", api.Object{"donations_allowed": true}).Is(http.StatusOK)
	groups := "/wallets/" + s.Wallet + "/groups"
	get := func(path string) (g models.Group) {
		w.Call("GET", groups+path, nil).Into(http.StatusOK, &g)
		return g
	}

	// It comes with the first payment, or before it.
	in := func(body api.Object, group any) api.Object { body["group"] = group; return body }
	sale := w.Checkout(s, in(api.NewCard(s.Seller, "order-1", "card-1"), api.Object{"id": "summer", "label": "Summer"}))
	if sale.GroupID == nil || *sale.GroupID != "summer" {
		t.Fatalf("payment = %+v, want it in the group", sale)
	}
	w.Checkout(s, in(api.NewCard(s.Seller, "order-2", "card-2"), api.Object{"id": "summer"}))
	gift := in(api.NewCard(s.Seller, "gift", "card-3"), api.Object{"id": "summer"})
	gift["donation"] = true
	w.Checkout(s, gift)
	w.Checkout(s, in(api.NewPix(s.Seller, "unpaid"), api.Object{"id": "summer"}))
	w.Call("PUT", groups+"/winter", api.Object{"label": "Winter"}).Is(http.StatusOK)
	w.Call("POST", "/intents/"+sale.ID.String()+"/refunds", api.Object{"idempotency_key": "all"}).Is(http.StatusCreated)

	summer := get("/summer")
	want := models.Totals{
		Currency: "BRL", Sales: 2, SalesCents: 2 * sale.AmountCents, Donations: 1, DonationsCents: sale.AmountCents,
		RefundedCents: sale.AmountCents, FeeCents: sale.FeeCents,
	}
	if summer.Label != "Summer" || len(summer.Totals) != 1 || summer.Totals[0] != want {
		t.Errorf("summer = %+v, want %+v", summer, want)
	}
	if other := get("/summer?sandbox=true"); len(other.Totals) != 0 {
		t.Errorf("the sandbox has the real totals: %+v", other)
	}

	w.Call("PUT", groups+"/summer", api.Object{"label": "Summer 2027"}).Is(http.StatusOK)
	if g := get("/summer"); g.Label != "Summer 2027" {
		t.Errorf("label = %q", g.Label)
	}
	var list struct{ Items []models.Group }
	w.Call("GET", groups, nil).Into(http.StatusOK, &list)
	if len(list.Items) != 2 {
		t.Errorf("groups = %+v, want 2", list.Items)
	}
	w.Receive()
	if got := w.App.Last()["group_id"]; got != "summer" {
		t.Errorf("group_id in the webhook = %v", got)
	}

	// The same ID in another wallet is another group, and nobody else's.
	other := w.NewShop()
	w.Call("GET", "/wallets/"+other.Wallet+"/groups/summer", nil).Is(http.StatusNotFound)
	w.CallAs(uuid.NewV7().String(), "GET", groups+"/summer", nil).Is(http.StatusForbidden)
	w.CallKey(w.NewKey(other.Wallet).Key, "GET", groups+"/summer", nil).Is(http.StatusForbidden)
}
