package app

import (
	"encoding/csv"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"payssage/internal/providers/fakes/mercadopago"
	"payssage/models"
)

func TestReports_Sellers(t *testing.T) {
	w := newWorld(t)
	s := w.newShop() // with a fee of 5%
	second := w.connect(s.wallet, 9000000900)
	path := "/wallets/" + s.wallet + "/reports/sellers"
	w.call("PATCH", "/wallets/"+s.wallet+"/settings", object{"donations_allowed": true}).is(http.StatusOK)

	kept := newCard(s.seller, "1", "card-1")
	kept["group"] = object{"id": "summer"}
	sale := w.checkout(s, kept)
	partly := w.checkout(s, newCard(s.seller, "2", "card-2"))
	w.call("POST", "/intents/"+partly.ID.String()+"/refunds", object{"amount_cents": 2000, "idempotency_key": "1"}).is(http.StatusCreated)
	lost := w.checkout(s, newCard(s.seller, "3", "card-3"))
	gift := newCard(s.seller, "4", "card-4")
	gift["donation"] = true
	w.checkout(s, gift)
	w.checkout(s, newPix(s.seller, "unpaid"))
	w.checkout(shop{wallet: s.wallet, seller: second}, newCard(second, "5", "card-5"))
	w.receive()
	w.outcome(lost, mercadopago.Disputed)
	w.receive()
	w.outcome(lost, mercadopago.Lost)
	w.receive()

	read := func(query string) map[string]models.SellerReport {
		var list struct{ Items []models.SellerReport }
		w.call("GET", path+query, nil).into(http.StatusOK, &list)
		bySeller := map[string]models.SellerReport{}
		for _, r := range list.Items {
			bySeller[r.SellerID.String()] = r
		}
		return bySeller
	}
	all := read("")
	got := all[s.seller]
	want := models.SellerReport{
		Currency: "BRL", Sales: 3, SalesCents: 15000, Donations: 1, DonationsCents: 5000, RefundedCents: 2000, ChargedBackCents: 5000,
		FeeCents: got.FeeCents,
		SellerID: got.SellerID, ProviderFeeCents: got.ProviderFeeCents, NetCents: got.NetCents, ToReleaseCents: got.ToReleaseCents,
		RefundedPayments: 1, DisputedPayments: 1, RefundRate: 0.25, DisputeRate: 0.25,
	}
	if len(all) != 2 || got != want {
		t.Errorf("report = %+v, want %+v", got, want)
	}
	// Whatever came in went somewhere.
	if in, out := got.SalesCents+got.DonationsCents, got.ProviderFeeCents+got.FeeCents+got.NetCents+got.RefundedCents+got.ChargedBackCents; in != out {
		t.Errorf("%d cents came in and %d are explained: %+v", in, out, got)
	}

	summer := read("?group_id=summer")
	if len(summer) != 1 || summer[s.seller].SalesCents != sale.AmountCents {
		t.Errorf("group = %+v", summer)
	}
	if later := read("?since=" + url.QueryEscape(time.Now().Add(time.Hour).Format(time.RFC3339))); len(later) != 0 {
		t.Errorf("later = %+v, want nothing", later)
	}
	if sandbox := read("?sandbox=true"); len(sandbox) != 0 {
		t.Errorf("sandbox = %+v, want nothing", sandbox)
	}
}

func TestReports_Files(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	body := newCard(s.seller, "1", "card-1")
	body["group"] = object{"id": "summer"}
	w.checkout(s, body)
	w.checkout(s, newCard(s.seller, "2", "card-2"))
	rows := func(path string) [][]string {
		rows, err := csv.NewReader(strings.NewReader(string(w.call("GET", "/wallets/"+s.wallet+path, nil).Body))).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	if got := rows("/reports/sellers.csv?group_id=summer"); len(got) != 2 || got[1][0] != s.seller || got[1][3] != "5000" {
		t.Errorf("sellers = %v", got)
	}
	if got := rows("/payments.csv?group_id=summer"); len(got) != 2 || got[1][15] == "" || got[1][18] == "" {
		t.Errorf("payments = %v, want one with its net and release date", got)
	}
}

func TestReports_WhoReads(t *testing.T) {
	w := newWorld(t)
	org := w.newOrg()
	wallet := w.id(w.call("POST", "/wallets", object{"name": "Main", "organization_id": org}))
	finance, member := w.join(org, "finance"), w.join(org, "member")
	for _, path := range []string{"/reports/sellers", "/reports/sellers.csv", "/payments.csv"} {
		w.callAs(finance.String(), "GET", "/wallets/"+wallet+path, nil).is(http.StatusOK)
		w.callAs(member.String(), "GET", "/wallets/"+wallet+path, nil).is(http.StatusForbidden)
	}
}

func TestSellers_Paused(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	seller, pay := "/wallets/"+s.wallet+"/sellers/"+s.seller, "/wallets/"+s.wallet+"/intents"
	before := w.checkout(s, newPix(s.seller, "1"))
	w.call("PATCH", seller, object{"paused": true}).is(http.StatusNoContent)
	if got := w.sellers(s.wallet)[0]; !got.Paused || !got.Connected {
		t.Errorf("seller = %+v, want them paused and still connected", got)
	}
	w.call("POST", pay, newCard(s.seller, "2", "card-2")).problem(http.StatusConflict, "seller-paused")

	// What was open finishes, and can be refunded.
	w.receive()
	w.outcome(before, mercadopago.Approved)
	w.receive()
	w.call("POST", "/intents/"+before.ID.String()+"/refunds", object{"idempotency_key": "all"}).is(http.StatusCreated)

	w.call("PATCH", seller, object{"paused": false}).is(http.StatusNoContent)
	w.call("POST", pay, newCard(s.seller, "2", "card-2")).is(http.StatusCreated)

	other := w.newShop()
	w.call("PATCH", "/wallets/"+other.wallet+"/sellers/"+s.seller, object{"paused": true}).is(http.StatusNotFound)
	w.callKey(w.newKey(s.wallet).Key, "PATCH", seller, object{"paused": true}).is(http.StatusUnauthorized)
}
