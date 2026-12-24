package app

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"payssage/internal/features/sandbox"
	"payssage/models"
)

// page opens one of the fake's pages as a browser would.
func (w *world) page(method, address string, form url.Values) answer {
	w.t.Helper()
	path := strings.TrimPrefix(address, "http://payssage.test")
	header := http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}
	req := w.send(method, path, []byte(form.Encode()), header)
	return req
}

func (w *world) switchSandbox(wallet string, on bool) {
	w.t.Helper()
	w.call("PATCH", "/wallets/"+wallet+"/sandbox", object{"sandbox": on}).is(http.StatusNoContent)
}

// connectSandbox approves the connection on the fake's own page.
func (w *world) connectSandbox(s shop, seller string) (sellerID string) {
	w.t.Helper()
	body := object{"flow": "seller", "wallet_id": s.wallet, "final_redirect_url": "https://app.test/done"}
	if seller != "" {
		body["seller_id"] = seller
	}
	var consent string
	w.call("POST", "/providers/mercadopago/connect", body).into(http.StatusOK, &consent)
	page := w.page("GET", consent, nil)
	if !strings.Contains(string(page.Body), "Nothing here is real") {
		w.t.Fatalf("consent page = %s", page.Body)
	}
	_, account, _ := strings.Cut(string(page.Body), `name="seller" value="`)
	account, _, _ = strings.Cut(account, `"`)
	at, _ := url.Parse(consent)
	q := url.Values{"state": {at.Query().Get("state")}, "seller": {account}, "approve": {"yes"}}
	back, _ := url.Parse(w.page("GET", "/sandbox/mercadopago/authorization/answer?"+q.Encode(), nil).Header.Get("Location"))
	var done string
	w.send("GET", "/providers/mercadopago/callback?"+back.RawQuery, nil, http.Header{}).into(http.StatusOK, &done)
	to, _ := url.Parse(done)
	return to.Query().Get("credential_id")
}

// wait gives the online fake's webhooks, which come on their own, time to
// arrive.
func (w *world) wait(events ...string) {
	w.t.Helper()
	for range 50 {
		w.jobs.run(w.t)
		if slices.Equal(w.app.events(), events) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	wantEvents(w.t, w, events...)
}

// A sandbox wallet goes through a whole sale by hand, and never reaches the
// real provider.
func TestSandbox_PixByHand(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	w.switchSandbox(s.wallet, true)

	// The real connection is never used instead.
	w.call("POST", "/wallets/"+s.wallet+"/intents", univentsPix(s.seller, "order-1")).problem(http.StatusConflict, "seller-not-connected")
	if got := w.connectSandbox(s, s.seller); got != s.seller {
		t.Fatalf("seller = %s, want the same ID as its real connection, %s", got, s.seller)
	}

	intent := w.checkout(s, univentsPix(s.seller, "order-1"))
	if !intent.Sandbox || intent.SandboxURL == "" {
		t.Fatalf("intent = %+v, want sandbox, with its page", intent)
	}
	w.wait("payment.pending")
	page := w.page("GET", intent.SandboxURL, nil)
	if !strings.Contains(string(page.Body), "R$ 50.00") {
		t.Errorf("page = %s", page.Body)
	}
	w.page("POST", intent.SandboxURL, url.Values{"outcome": {"approved"}}).is(http.StatusOK)
	w.wait("payment.pending", "payment.succeeded")
	if w.app.last()["sandbox"] != true {
		t.Errorf("event = %v, want sandbox true", w.app.last())
	}
	if n := len(w.mp.Requests("POST", "/v1/payments")); n != 0 {
		t.Errorf("%d payments reached the real provider", n)
	}
}

// Only made-up cards and people are taken, and the outcome of a card is
// picked on its page.
func TestSandbox_Cards(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	w.switchSandbox(s.wallet, true)
	w.connectSandbox(s, s.seller)

	tokens := "/sandbox/mercadopago/v1/card_tokens"
	w.send("POST", tokens, object{"card_number": "4111111111111111"}, http.Header{}).is(http.StatusBadRequest)
	var token struct{ ID string }
	w.send("POST", tokens, object{"card_number": "5031433215406351", "cardholder": object{"name": "FUND"}}, http.Header{}).into(http.StatusCreated, &token)
	if got := w.checkout(s, univentsCard(s.seller, "order-1", token.ID)); got.Status != models.IntentStatusRejected {
		t.Errorf("status = %s, want rejected", got.Status)
	}
	w.wait("payment.rejected")
	byHand := w.checkout(s, univentsCard(s.seller, "order-2", "any"))
	if byHand.Status != models.IntentStatusInReview {
		t.Fatalf("status = %s, want in_review until someone picks", byHand.Status)
	}
	w.wait("payment.rejected", "payment.in_review")
	w.page("POST", byHand.SandboxURL, url.Values{"outcome": {"declined"}}).is(http.StatusOK)
	w.wait("payment.rejected", "payment.in_review", "payment.rejected")

	person := univentsCard(s.seller, "order-3", "any")
	person["checkout_provider_data"].(object)["payer"] = object{"email": "someone@gmail.com", "identification_type": "CPF", "identification_number": "52998224725"}
	w.call("POST", "/wallets/"+s.wallet+"/intents", person).problem(http.StatusBadRequest, "provider-rejected")
}

// Each payment stays on the side it was made on, and the same order never
// mixes the two.
func TestSandbox_Switching(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	live := w.checkout(s, univentsPix(s.seller, "order-1"))

	var preview models.SandboxSwitch
	w.call("GET", "/wallets/"+s.wallet+"/sandbox", nil).into(http.StatusOK, &preview)
	if !preview.Sandbox || preview.ChargesForReal || preview.OpenPayments != 1 || len(preview.SellersNotConnected) != 1 {
		t.Errorf("preview = %+v, want to sandbox, 1 open payment and 1 seller not connected", preview)
	}
	w.switchSandbox(s.wallet, true)
	w.connectSandbox(s, s.seller)
	test := w.checkout(s, univentsCard(s.seller, "order-1", "approved.1"))
	if test.ID == live.ID || !test.Sandbox || test.Status != models.IntentStatusSucceeded {
		t.Fatalf("sandbox payment = %+v, want a new one, paid", test)
	}

	// The real one finishes for real while the wallet is in sandbox.
	w.call("POST", "/intents/"+live.ID.String()+"/cancel", nil).is(http.StatusOK)
	if len(w.mp.Requests("PUT", "/v1/payments/"+live.TransactionID())) != 1 {
		t.Error("the real payment was not cancelled at the real provider")
	}

	w.switchSandbox(s.wallet, false)
	w.call("GET", "/wallets/"+s.wallet+"/sandbox", nil).into(http.StatusOK, &preview)
	if len(preview.SellersNotConnected) != 0 {
		t.Error("both sides are connected, so nothing has to be connected again")
	}
	// Paid in sandbox is not paid: the order is charged for real.
	paid := w.checkout(s, univentsCard(s.seller, "order-1", "card-1"))
	if paid.Sandbox || paid.ID == test.ID {
		t.Errorf("payment = %+v, want a real one", paid)
	}
	w.call("POST", "/intents/"+test.ID.String()+"/refund", nil).is(http.StatusOK)
	if got := w.intent(test.ID.String()); !got.Sandbox {
		t.Error("the sandbox payment changed side")
	}
}

func TestSandbox_NoControlOnline(t *testing.T) {
	w := newWorld(t)
	w.send("POST", "/sandbox/mercadopago/_fake/next", object{"outcome": "approved"}, http.Header{}).is(http.StatusNotFound)
	w.page("GET", "/sandbox/mercadopago/pay/1/guess", nil).is(http.StatusNotFound)
}

func TestSandbox_OldDataGoes(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	live := w.checkout(s, univentsPix(s.seller, "order-1"))
	w.switchSandbox(s.wallet, true)
	w.connectSandbox(s, s.seller)
	test := w.checkout(s, univentsPix(s.seller, "order-2"))
	for _, table := range []string{"intents", "sandbox_accounts"} {
		_, err := w.pool.Exec(t.Context(), `UPDATE `+table+` SET updated_at = now() - interval '91 days'`)
		if err != nil {
			t.Fatal(err)
		}
	}
	w.runJob(sandbox.CleanupArgs{})
	w.call("GET", "/intents/"+test.ID.String(), nil).is(http.StatusNotFound)
	w.call("GET", "/intents/"+live.ID.String(), nil).is(http.StatusOK)
}
