package sandbox_test

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"payssage/internal/testsetup/api"
	"payssage/models"
)

// openPage opens one of the fake's pages as a browser would.
func openPage(w *api.API, method, address string, form url.Values) api.Answer {
	w.T.Helper()
	path := strings.TrimPrefix(address, "http://payssage.test")
	header := http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}
	req := w.Send(method, path, []byte(form.Encode()), header)
	return req
}

// connectSandbox approves the connection on the fake's own page.
func connectSandbox(w *api.API, s api.Shop, seller string) (sellerID string) {
	w.T.Helper()
	body := api.Object{"flow": "seller", "wallet_id": s.Wallet, "final_redirect_url": "https://app.test/done"}
	if seller != "" {
		body["seller_id"] = seller
	}
	var consent string
	w.Call("POST", "/providers/mercadopago/connect", body).Into(http.StatusOK, &consent)
	page := openPage(w, "GET", consent, nil)
	if !strings.Contains(string(page.Body), "Nothing here is real") {
		w.T.Fatalf("consent page = %s", page.Body)
	}
	_, account, _ := strings.Cut(string(page.Body), `name="seller" value="`)
	account, _, _ = strings.Cut(account, `"`)
	at, _ := url.Parse(consent)
	q := url.Values{"state": {at.Query().Get("state")}, "seller": {account}, "approve": {"yes"}}
	back, _ := url.Parse(openPage(w, "GET", "/sandbox/mercadopago/authorization/answer?"+q.Encode(), nil).Header.Get("Location"))
	var done string
	w.Send("GET", "/providers/mercadopago/callback?"+back.RawQuery, nil, http.Header{}).Into(http.StatusOK, &done)
	return w.SellerOf(s.Wallet, account)
}

// wait gives the online fake's webhooks, which come on their own, time to
// arrive.
func wait(w *api.API, events ...string) {
	w.T.Helper()
	for range 50 {
		w.Jobs.Work(w.T)
		if slices.Equal(w.App.Events(), events) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	api.WantEvents(w.T, w, events...)
}

// A sandbox wallet goes through a whole sale by hand, and never reaches the
// real provider.
func TestSandbox_PixByHand(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	w.SwitchSandbox(s.Wallet, true)

	// The real connection is never used instead.
	w.Call("POST", "/wallets/"+s.Wallet+"/intents", api.NewPix(s.Seller, "order-1")).Problem(http.StatusConflict, "seller-not-connected")
	if got := connectSandbox(w, s, s.Seller); got != s.Seller {
		t.Fatalf("seller = %s, want the same ID as its real connection, %s", got, s.Seller)
	}

	intent := w.Checkout(s, api.NewPix(s.Seller, "order-1"))
	if !intent.Sandbox || intent.SandboxURL == "" {
		t.Fatalf("intent = %+v, want sandbox, with its page", intent)
	}
	wait(w, "payment.pending")
	page := openPage(w, "GET", intent.SandboxURL, nil)
	if !strings.Contains(string(page.Body), "R$ 50.00") {
		t.Errorf("page = %s", page.Body)
	}
	openPage(w, "POST", intent.SandboxURL, url.Values{"outcome": {"approved"}}).Is(http.StatusOK)
	wait(w, "payment.pending", "payment.succeeded")
	if w.App.Last()["sandbox"] != true {
		t.Errorf("event = %v, want sandbox true", w.App.Last())
	}
	if n := len(w.MP.Requests("POST", "/v1/payments")); n != 0 {
		t.Errorf("%d payments reached the real provider", n)
	}
}

// Only made-up cards and people are taken, and the outcome of a card is
// picked on its page.
func TestSandbox_Cards(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	w.SwitchSandbox(s.Wallet, true)
	connectSandbox(w, s, s.Seller)

	tokens := "/sandbox/mercadopago/v1/card_tokens"
	w.Send("POST", tokens, api.Object{"card_number": "4111111111111111"}, http.Header{}).Is(http.StatusBadRequest)
	var token struct{ ID string }
	w.Send("POST", tokens, api.Object{"card_number": "5031433215406351", "cardholder": api.Object{"name": "FUND"}}, http.Header{}).Into(http.StatusCreated, &token)
	if got := w.Checkout(s, api.NewCard(s.Seller, "order-1", token.ID)); got.Status != models.IntentStatusRejected {
		t.Errorf("status = %s, want rejected", got.Status)
	}
	wait(w, "payment.rejected")
	byHand := w.Checkout(s, api.NewCard(s.Seller, "order-2", "any"))
	if byHand.Status != models.IntentStatusInReview {
		t.Fatalf("status = %s, want in_review until someone picks", byHand.Status)
	}
	wait(w, "payment.rejected", "payment.in_review")
	openPage(w, "POST", byHand.SandboxURL, url.Values{"outcome": {"declined"}}).Is(http.StatusOK)
	wait(w, "payment.rejected", "payment.in_review", "payment.rejected")

	person := api.NewCard(s.Seller, "order-3", "any")
	person["buyer"] = api.Object{"email": "someone@gmail.com", "document": "52998224725"}
	w.Call("POST", "/wallets/"+s.Wallet+"/intents", person).Problem(http.StatusBadRequest, "provider-rejected")
}

// Each payment stays on the side it was made on, and the same order never
// mixes the two.
func TestSandbox_Switching(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	live := w.Checkout(s, api.NewPix(s.Seller, "order-1"))

	var preview models.SandboxSwitch
	w.Call("GET", "/wallets/"+s.Wallet+"/sandbox", nil).Into(http.StatusOK, &preview)
	if !preview.Sandbox || preview.ChargesForReal || preview.OpenPayments != 1 || len(preview.SellersNotConnected) != 1 {
		t.Errorf("preview = %+v, want to sandbox, 1 open payment and 1 seller not connected", preview)
	}
	w.SwitchSandbox(s.Wallet, true)
	connectSandbox(w, s, s.Seller)
	test := w.Checkout(s, api.NewCard(s.Seller, "order-1", "approved.1"))
	if test.ID == live.ID || !test.Sandbox || test.Status != models.IntentStatusSucceeded {
		t.Fatalf("sandbox payment = %+v, want a new one, paid", test)
	}

	// The real one finishes for real while the wallet is in sandbox.
	w.Call("POST", "/intents/"+live.ID.String()+"/cancel", nil).Is(http.StatusOK)
	if len(w.MP.Requests("PUT", "/v1/payments/"+live.TransactionID())) != 1 {
		t.Error("the real payment was not cancelled at the real provider")
	}

	w.SwitchSandbox(s.Wallet, false)
	w.Call("GET", "/wallets/"+s.Wallet+"/sandbox", nil).Into(http.StatusOK, &preview)
	if len(preview.SellersNotConnected) != 0 {
		t.Error("both sides are connected, so nothing has to be connected again")
	}
	// Paid in sandbox is not paid: the order is charged for real.
	paid := w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
	if paid.Sandbox || paid.ID == test.ID {
		t.Errorf("payment = %+v, want a real one", paid)
	}
	w.Call("POST", "/intents/"+test.ID.String()+"/refunds", api.Object{"idempotency_key": "all"}).Is(http.StatusCreated)
	if got := w.Intent(test.ID.String()); !got.Sandbox {
		t.Error("the sandbox payment changed side")
	}
}

func TestSandbox_NoControlOnline(t *testing.T) {
	w := api.New(t)
	w.Send("POST", "/sandbox/mercadopago/_fake/next", api.Object{"outcome": "approved"}, http.Header{}).Is(http.StatusNotFound)
	openPage(w, "GET", "/sandbox/mercadopago/pay/1/guess", nil).Is(http.StatusNotFound)
}

func TestSandbox_OldDataGoes(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	live := w.Checkout(s, api.NewPix(s.Seller, "order-1"))
	w.SwitchSandbox(s.Wallet, true)
	connectSandbox(w, s, s.Seller)
	test := w.Checkout(s, api.NewPix(s.Seller, "order-2"))
	for _, table := range []string{"intents", "sandbox_accounts"} {
		_, err := w.DB.Pool.Exec(t.Context(), `UPDATE `+table+` SET updated_at = now() - interval '91 days'`)
		if err != nil {
			t.Fatal(err)
		}
	}
	w.RunJob("sandbox.cleanup", nil)
	w.Call("GET", "/intents/"+test.ID.String(), nil).Is(http.StatusNotFound)
	w.Call("GET", "/intents/"+live.ID.String(), nil).Is(http.StatusOK)
}
