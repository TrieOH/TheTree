package app

import (
	"net/http"
	"testing"
	"uuid"

	"payssage/models"
)

func TestGroups(t *testing.T) {
	w := newWorld(t)
	s := w.newShop() // with a fee of 5%
	w.call("PATCH", "/wallets/"+s.wallet+"/settings", object{"donations_allowed": true}).is(http.StatusOK)
	groups := "/wallets/" + s.wallet + "/groups"
	get := func(path string) (g models.Group) {
		w.call("GET", groups+path, nil).into(http.StatusOK, &g)
		return g
	}

	// It comes with the first payment, or before it.
	in := func(body object, group any) object { body["group"] = group; return body }
	sale := w.checkout(s, in(newCard(s.seller, "order-1", "card-1"), object{"id": "summer", "label": "Summer"}))
	if sale.GroupID == nil || *sale.GroupID != "summer" {
		t.Fatalf("payment = %+v, want it in the group", sale)
	}
	w.checkout(s, in(newCard(s.seller, "order-2", "card-2"), object{"id": "summer"}))
	gift := in(newCard(s.seller, "gift", "card-3"), object{"id": "summer"})
	gift["donation"] = true
	w.checkout(s, gift)
	w.checkout(s, in(newPix(s.seller, "unpaid"), object{"id": "summer"}))
	w.call("PUT", groups+"/winter", object{"label": "Winter"}).is(http.StatusOK)
	w.call("POST", "/intents/"+sale.ID.String()+"/refund", nil).is(http.StatusOK)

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

	w.call("PUT", groups+"/summer", object{"label": "Summer 2027"}).is(http.StatusOK)
	if g := get("/summer"); g.Label != "Summer 2027" {
		t.Errorf("label = %q", g.Label)
	}
	var list struct{ Items []models.Group }
	w.call("GET", groups, nil).into(http.StatusOK, &list)
	if len(list.Items) != 2 {
		t.Errorf("groups = %+v, want 2", list.Items)
	}
	w.receive()
	if got := w.app.last()["group_id"]; got != "summer" {
		t.Errorf("group_id in the webhook = %v", got)
	}

	// The same ID in another wallet is another group, and nobody else's.
	other := w.newShop()
	w.call("GET", "/wallets/"+other.wallet+"/groups/summer", nil).is(http.StatusNotFound)
	w.callAs(uuid.NewV7().String(), "GET", groups+"/summer", nil).is(http.StatusForbidden)
	w.callKey(w.newKey(other.wallet).Key, "GET", groups+"/summer", nil).is(http.StatusForbidden)
}

// Univents sends external_group, and keeps getting it back.
func TestGroups_Univents(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	intent := w.checkout(s, univentsCard(s.seller, "order-1", "card-1"))
	if intent.ExternalGroup == nil || *intent.ExternalGroup != "edition-1" || *intent.GroupID != "edition-1" {
		t.Errorf("payment = %+v", intent)
	}
	w.call("GET", "/wallets/"+s.wallet+"/groups/edition-1", nil).is(http.StatusOK)
}
