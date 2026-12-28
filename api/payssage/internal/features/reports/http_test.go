package reports_test

import (
	"encoding/csv"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"payssage/internal/providers/fakes/mercadopago"
	"payssage/internal/testsetup/api"
	"payssage/models"
)

func TestReports_Sellers(t *testing.T) {
	w := api.New(t)
	s := w.NewShop() // with a fee of 5%
	second := w.Connect(s.Wallet, 9000000900)
	path := "/wallets/" + s.Wallet + "/reports/sellers"
	w.Call("PATCH", "/wallets/"+s.Wallet+"/settings", api.Object{"donations_allowed": true}).Is(http.StatusOK)

	kept := api.NewCard(s.Seller, "1", "card-1")
	kept["group"] = api.Object{"id": "summer"}
	sale := w.Checkout(s, kept)
	partly := w.Checkout(s, api.NewCard(s.Seller, "2", "card-2"))
	w.Call("POST", "/intents/"+partly.ID.String()+"/refunds", api.Object{"amount_cents": 2000, "idempotency_key": "1"}).Is(http.StatusCreated)
	lost := w.Checkout(s, api.NewCard(s.Seller, "3", "card-3"))
	gift := api.NewCard(s.Seller, "4", "card-4")
	gift["donation"] = true
	w.Checkout(s, gift)
	w.Checkout(s, api.NewPix(s.Seller, "unpaid"))
	w.Checkout(api.Shop{Wallet: s.Wallet, Seller: second}, api.NewCard(second, "5", "card-5"))
	w.Receive()
	w.Outcome(lost, mercadopago.Disputed)
	w.Receive()
	w.Outcome(lost, mercadopago.Lost)
	w.Receive()

	read := func(query string) map[string]models.SellerReport {
		var list struct{ Items []models.SellerReport }
		w.Call("GET", path+query, nil).Into(http.StatusOK, &list)
		bySeller := map[string]models.SellerReport{}
		for _, r := range list.Items {
			bySeller[r.SellerID.String()] = r
		}
		return bySeller
	}
	all := read("")
	got := all[s.Seller]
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
	if len(summer) != 1 || summer[s.Seller].SalesCents != sale.AmountCents {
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
	w := api.New(t)
	s := w.NewShop()
	body := api.NewCard(s.Seller, "1", "card-1")
	body["group"] = api.Object{"id": "summer"}
	w.Checkout(s, body)
	w.Checkout(s, api.NewCard(s.Seller, "2", "card-2"))
	rows := func(path string) [][]string {
		rows, err := csv.NewReader(strings.NewReader(string(w.Call("GET", "/wallets/"+s.Wallet+path, nil).Body))).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	if got := rows("/reports/sellers.csv?group_id=summer"); len(got) != 2 || got[1][0] != s.Seller || got[1][3] != "5000" {
		t.Errorf("sellers = %v", got)
	}
	if got := rows("/payments.csv?group_id=summer"); len(got) != 2 || got[1][15] == "" || got[1][18] == "" {
		t.Errorf("payments = %v, want one with its net and release date", got)
	}
}

func TestReports_WhoReads(t *testing.T) {
	w := api.New(t)
	org := w.NewOrg()
	wallet := w.ID(w.Call("POST", "/wallets", api.Object{"name": "Main", "organization_id": org}))
	finance, member := w.Join(org, "finance"), w.Join(org, "member")
	for _, path := range []string{"/reports/sellers", "/reports/sellers.csv", "/payments.csv"} {
		w.CallAs(finance.String(), "GET", "/wallets/"+wallet+path, nil).Is(http.StatusOK)
		w.CallAs(member.String(), "GET", "/wallets/"+wallet+path, nil).Is(http.StatusForbidden)
	}
}

func TestSellers_Paused(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	seller, pay := "/wallets/"+s.Wallet+"/sellers/"+s.Seller, "/wallets/"+s.Wallet+"/intents"
	before := w.Checkout(s, api.NewPix(s.Seller, "1"))
	w.Call("PATCH", seller, api.Object{"paused": true}).Is(http.StatusNoContent)
	if got := w.Sellers(s.Wallet)[0]; !got.Paused || !got.Connected {
		t.Errorf("seller = %+v, want them paused and still connected", got)
	}
	w.Call("POST", pay, api.NewCard(s.Seller, "2", "card-2")).Problem(http.StatusConflict, "seller-paused")

	// What was open finishes, and can be refunded.
	w.Receive()
	w.Outcome(before, mercadopago.Approved)
	w.Receive()
	w.Call("POST", "/intents/"+before.ID.String()+"/refunds", api.Object{"idempotency_key": "all"}).Is(http.StatusCreated)

	w.Call("PATCH", seller, api.Object{"paused": false}).Is(http.StatusNoContent)
	w.Call("POST", pay, api.NewCard(s.Seller, "2", "card-2")).Is(http.StatusCreated)

	other := w.NewShop()
	w.Call("PATCH", "/wallets/"+other.Wallet+"/sellers/"+s.Seller, api.Object{"paused": true}).Is(http.StatusNotFound)
	w.CallKey(w.NewKey(s.Wallet).Key, "PATCH", seller, api.Object{"paused": true}).Is(http.StatusUnauthorized)
}
