package stripe_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"payssage/internal/providers/fakes/script"
	"payssage/internal/providers/fakes/stripe"
	"payssage/internal/testsetup/api"
	"payssage/models"
)

// newStripeShop is a wallet on the client's own Stripe platform, with a
// seller who finished the sign-up.
func newStripeShop(w *api.API) api.Shop {
	w.T.Helper()
	s := stripeWallet(w)
	s.Seller = stripeSeller(w, s, "yes")
	w.Listen(s.Wallet)
	return s
}

func stripeWallet(w *api.API) api.Shop {
	w.T.Helper()
	s := api.Shop{Wallet: w.ID(w.Call("POST", "/wallets", api.Object{"name": "stripe"}))}
	app := stripe.App{SecretKey: "sk_live_1", ClientID: "ca_1", WebhookSecret: "whsec_1"}
	w.Stripe.AddApp(app)
	w.Stripe.AddApp(stripe.App{SecretKey: "sk_test_1", ClientID: "ca_test_1", WebhookSecret: "whsec_t"})
	var c models.Collector
	w.Call("POST", "/wallets/"+s.Wallet+"/collectors", api.Object{
		"provider": "stripe", "name": "platform", "client_id": app.ClientID, "client_secret": app.SecretKey, "webhook_secret": app.WebhookSecret, "public_key": "pk_live_1",
		"sandbox": api.Object{"client_id": "ca_test_1", "client_secret": "sk_test_1", "webhook_secret": "whsec_t", "public_key": "pk_test_1"},
	}).Into(http.StatusCreated, &c)
	app.WebhookURL = strings.TrimPrefix(c.WebhookURL, "http://payssage.test")
	w.Stripe.AddApp(app)
	w.Stripe.AddApp(stripe.App{SecretKey: "sk_test_1", ClientID: "ca_test_1", WebhookSecret: "whsec_t", WebhookURL: strings.TrimPrefix(c.SandboxWebhookURL, "http://payssage.test")})
	w.Call("PATCH", "/wallets/"+s.Wallet+"/fee", api.Object{"fee_bps": 500}).Is(http.StatusNoContent)
	return s
}

// stripeSeller takes a seller through Stripe's sign-up page and back.
func stripeSeller(w *api.API, s api.Shop, done string) string {
	w.T.Helper()
	var page string
	w.Call("POST", "/providers/stripe/connect", api.Object{
		"flow": "seller", "wallet_id": s.Wallet, "final_redirect_url": "https://app.test/done", "reference": "organizer-7",
		"business": api.Object{"type": "person", "name": "Example events", "category": "7922"},
	}).Into(http.StatusOK, &page)
	finishSignUp(w, page, done)
	sellers := w.Sellers(s.Wallet)
	return sellers[len(sellers)-1].ID.String()
}

func finishSignUp(w *api.API, page, done string) {
	w.T.Helper()
	browser := &api.API{T: w.T, Handler: w.Stripe}
	back := browser.Send("GET", strings.TrimPrefix(page, "http://stripe.test")+"?done="+done, nil, http.Header{}).Header.Get("Location")
	home := w.Send("GET", strings.TrimPrefix(back, "http://payssage.test"), nil, http.Header{})
	home.Is(http.StatusFound)
	if to := home.Header.Get("Location"); to != "https://app.test/done" {
		w.T.Fatalf("the browser ends at %q", to)
	}
}

func stripeOutcome(w *api.API, intent models.Intent, o stripe.Outcome) {
	w.T.Helper()
	err := w.Stripe.Set(intent.TransactionID(), o)
	if err != nil {
		w.T.Fatal(err)
	}
}

// The same requests as on MercadoPago, and the same answers: an app doesn't
// know which provider it's on.
func TestStripe_CardSaleAndRefunds(t *testing.T) {
	w := api.New(t)
	s := newStripeShop(w)
	intent := w.NewOrder(s)
	if intent.Status != models.IntentStatusSucceeded || intent.Provider != "stripe" {
		t.Fatalf("intent = %s on %s", intent.Status, intent.Provider)
	}
	sent := w.Stripe.Requests("POST", "/v1/payment_intents")[0]
	if sent.Body["application_fee_amount"] != "250" || sent.Header.Get("Stripe-Account") == "" || sent.Header.Get("Idempotency-Key") != intent.ID.String() {
		t.Errorf("sent %v on account %q", sent.Body, sent.Header.Get("Stripe-Account"))
	}
	w.Receive()
	paid := w.Intent(intent.ID.String())
	if paid.FeeReceivedCents == nil || *paid.FeeReceivedCents != 250 || paid.PaidAt == nil {
		t.Errorf("fee received = %v, paid at %v", paid.FeeReceivedCents, paid.PaidAt)
	}

	var refund models.Refund
	w.Refund(intent, api.Object{"items": []api.Object{{"item_id": intent.Items[0].ID, "quantity": 1}}, "idempotency_key": "1"}).Into(http.StatusCreated, &refund)
	w.Refund(intent, api.Object{"idempotency_key": "2"}).Is(http.StatusCreated)
	w.Receive()
	paid = w.Intent(intent.ID.String())
	if paid.Status != models.IntentStatusRefunded || paid.RefundedCents != 5000 || paid.FeeRefundedCents != 250 {
		t.Errorf("payment = %s, %d refunded, %d of the cut", paid.Status, paid.RefundedCents, paid.FeeRefundedCents)
	}
	api.WantEvents(t, w, "payment.succeeded", "refund.succeeded", "refund.succeeded", "payment.refunded")
}

// Stripe lists our cut of a Pix only some seconds after it's paid.
func TestStripe_Pix(t *testing.T) {
	w := api.New(t)
	s := newStripeShop(w)
	body := api.NewPix(s.Seller, "order-1")
	body["expires_at"] = time.Now().Add(10 * time.Minute)
	intent := w.Checkout(s, body)
	if intent.Pix == nil || intent.Pix.QRCode == "" || intent.Pix.ExpiresAt == nil {
		t.Fatalf("pix = %+v", intent.Pix)
	}
	w.Receive()
	stripeOutcome(w, intent, stripe.Approved)
	w.Receive()
	if got := w.Intent(intent.ID.String()); got.Status != models.IntentStatusSucceeded || got.FeeReceivedCents != nil {
		t.Fatalf("payment = %s with a cut of %v, want paid, and the cut not known yet", got.Status, got.FeeReceivedCents)
	}
	w.Jobs.Work(t, "payment.check")
	if got := w.Intent(intent.ID.String()); got.FeeReceivedCents == nil || *got.FeeReceivedCents != 250 {
		t.Errorf("cut = %v after the check, want 250", got.FeeReceivedCents)
	}
	api.WantEvents(t, w, "payment.pending", "payment.succeeded")
}

func TestStripe_DeadlineAndLostAnswer(t *testing.T) {
	w := api.New(t)
	s := newStripeShop(w)
	open := w.Checkout(s, api.NewPix(s.Seller, "open"))
	w.PassDeadline(open)
	if got := w.Intent(open.ID.String()).Status; got != models.IntentStatusCancelled {
		t.Errorf("payment past its deadline = %s, want cancelled", got)
	}

	for range 12 {
		w.Stripe.Fail(stripe.OpCreate, script.Failure{Drop: true, AfterDoing: true})
	}
	if got := w.Checkout(s, api.NewCard(s.Seller, "lost", "pm_1")).Status; got != models.IntentStatusSucceeded {
		t.Errorf("payment whose answer was lost = %s, want succeeded", got)
	}
	if n := len(w.Stripe.Payments(w.Sellers(s.Wallet)[0].ProviderUserID)); n != 2 {
		t.Errorf("%d payments at Stripe, want 2", n)
	}
}

func TestStripe_Refusals(t *testing.T) {
	w := api.New(t)
	s := newStripeShop(w)
	for outcome, want := range map[stripe.Outcome]models.IntentStatusDetail{
		stripe.NoMoney: models.StatusDetailInsufficientFunds, stripe.WrongCode: models.StatusDetailInvalidSecurityCode,
		stripe.OldCard: models.StatusDetailExpiredCard, stripe.Declined: models.StatusDetailOther,
	} {
		w.Stripe.Next(outcome)
		body := api.NewCard(s.Seller, string(outcome), "pm_1")
		body["buyer"] = api.Object{"email": string(outcome) + "@example.com", "document": "12345678909"[:10] + strconv.Itoa(len(outcome)%10)}
		got := w.Checkout(s, body)
		if got.Status != models.IntentStatusRejected || *got.StatusDetail != want || len(got.NextSteps) == 0 {
			t.Errorf("%s = %s, %v, next %v", outcome, got.Status, *got.StatusDetail, got.NextSteps)
		}
	}
	body := api.NewCard(s.Seller, "parts", "pm_1")
	body["card"].(api.Object)["installments"] = 3
	w.Call("POST", "/wallets/"+s.Wallet+"/intents", body).Problem(http.StatusBadRequest, "no-installments")
}

func TestStripe_ThreeDSecure(t *testing.T) {
	w := api.New(t)
	s := newStripeShop(w)
	w.Stripe.Next(stripe.NeedsBank)
	body := api.NewCard(s.Seller, "order-1", "pm_1")
	body["card"].(api.Object)["return_url"] = "https://app.test/back"
	intent := w.Checkout(s, body)
	if a := intent.NextAction; a == nil || a.Type != "three_d_secure" || a.URL == "" {
		t.Fatalf("next_action = %+v, want the bank's page", a)
	}
	if got := w.Stripe.Requests("POST", "/v1/payment_intents")[0].Body["return_url"]; got != "https://app.test/back" {
		t.Errorf("return_url = %v", got)
	}
	stripeOutcome(w, intent, stripe.Approved)
	w.Receive()
	if got := w.Intent(intent.ID.String()); got.Status != models.IntentStatusSucceeded || got.NextAction != nil {
		t.Errorf("payment = %s, next_action %+v", got.Status, got.NextAction)
	}
}

// Stripe's dispute webhook doesn't carry our ID: it's found by the payment.
func TestStripe_Dispute(t *testing.T) {
	w := api.New(t)
	s := newStripeShop(w)
	intent := w.Checkout(s, api.NewCard(s.Seller, "order-1", "pm_1"))
	w.Receive()
	stripeOutcome(w, intent, stripe.Disputed)
	w.Receive()
	if got := w.Disputes(intent); len(got) != 1 || got[0].Status != models.DisputeStatusOpened || got[0].RespondBy == nil || got[0].Reason != "fraudulent" {
		t.Fatalf("disputes = %+v", got)
	}
	stripeOutcome(w, intent, stripe.Lost)
	w.Receive()
	if got := w.Intent(intent.ID.String()).Status; got != models.IntentStatusChargedBack {
		t.Errorf("payment = %s, want charged_back", got)
	}
}

// Leaving the sign-up halfway: the seller can't sell, and goes on with the
// same account later.
func TestStripe_SignUp(t *testing.T) {
	w := api.New(t)
	s := stripeWallet(w)
	w.Listen(s.Wallet)
	s.Seller = stripeSeller(w, s, "no")
	seller := w.Sellers(s.Wallet)[0]
	if seller.Connected || seller.Ready {
		t.Fatalf("seller = %+v, want not ready", seller)
	}
	w.Call("POST", "/wallets/"+s.Wallet+"/intents", api.NewCard(s.Seller, "order-1", "pm_1")).Problem(http.StatusConflict, "seller-not-connected")

	var page string
	w.Call("POST", "/providers/stripe/connect", api.Object{"flow": "seller", "wallet_id": s.Wallet, "seller_id": s.Seller, "final_redirect_url": "https://app.test/done"}).Into(http.StatusOK, &page)
	finishSignUp(w, page, "yes")
	w.Receive()
	after := w.Sellers(s.Wallet)
	if len(after) != 1 || !after[0].Connected || after[0].ProviderUserID != seller.ProviderUserID || !slices.Contains(after[0].Methods, models.PaymentMethodPix) {
		t.Errorf("sellers = %+v, want the same one, ready, with Pix", after)
	}
	events := w.App.EventsAbout(true)
	if events[0] != "seller.signing_up" || !slices.Contains(events, "seller.connected") {
		t.Errorf("events = %v", events)
	}
	if n := len(w.Stripe.Requests("POST", "/v1/accounts")); n != 1 {
		t.Errorf("%d accounts were made, want 1", n)
	}
}

func TestStripe_Disconnecting(t *testing.T) {
	w := api.New(t)
	s := newStripeShop(w)
	open := w.Checkout(s, api.NewPix(s.Seller, "open"))
	w.Call("POST", "/providers/stripe/revoke", api.Object{"flow": "seller", "id": s.Seller}).Is(http.StatusNoContent)
	if got := w.Intent(open.ID.String()).Status; got != models.IntentStatusCancelled {
		t.Errorf("open payment = %s, want cancelled", got)
	}
	if n := len(w.Stripe.Requests("POST", "/oauth/deauthorize")); n != 1 {
		t.Errorf("disconnected %d times at Stripe, want once", n)
	}
}

// Sandbox is Stripe's own test mode, with the platform's test keys.
func TestStripe_Sandbox(t *testing.T) {
	w := api.New(t)
	s := newStripeShop(w)
	w.SwitchSandbox(s.Wallet, true)
	w.Call("POST", "/wallets/"+s.Wallet+"/intents", api.NewPix(s.Seller, "order-1")).Problem(http.StatusConflict, "seller-not-connected")
	test := api.Shop{Wallet: s.Wallet, Seller: stripeSeller(w, s, "yes")}
	intent := w.Checkout(test, api.NewCard(test.Seller, "order-1", "pm_1"))
	if !intent.Sandbox {
		t.Error("the payment isn't marked as sandbox")
	}
	w.Receive()
	for _, r := range w.Stripe.Requests("POST", "/v1/payment_intents") {
		if r.Header.Get("Authorization") != "Bearer sk_test_1" {
			t.Error("a real key was used in sandbox")
		}
	}
	if w.App.Last()["sandbox"] != true {
		t.Errorf("event = %v, want sandbox", w.App.Last())
	}
}

// Stripe's messages have the buyer in them. None of it is saved or sent on.
func TestStripe_WebhooksKeepNoBuyer(t *testing.T) {
	w := api.New(t)
	s := newStripeShop(w)
	intent := w.Checkout(s, api.NewPix(s.Seller, "order-1"))
	hook := w.Hooks[len(w.Hooks)-1]
	hook.Header = signedByStripe("whsec_1", []byte(strings.Replace(string(hook.Body), `"object":"payment_intent"`, `"object":"payment_intent","receipt_email":"private@example.com"`, 1)), &hook.Body, time.Now())
	w.Hooks = []script.Webhook{hook}
	w.Receive()
	var kept string
	err := w.Pool.QueryRow(t.Context(), `SELECT payload::text FROM webhook_events WHERE intent_id = $1`, intent.ID).Scan(&kept)
	if err != nil || strings.Contains(kept, "private@example.com") {
		t.Errorf("kept %s (%v)", kept, err)
	}

	hook.Header = signedByStripe("whsec_1", hook.Body, &hook.Body, time.Now().Add(-time.Hour))
	w.Send("POST", hook.URL, hook.Body, hook.Header).Problem(http.StatusUnauthorized, "webhook-signature-mismatch")
}

func TestProviders_SayWhatTheyCanDo(t *testing.T) {
	w := api.New(t)
	var list struct{ Items []models.ProviderCapabilities }
	w.Call("GET", "/providers", nil).Into(http.StatusOK, &list)
	if len(list.Items) != 2 || !list.Items[0].Installments || list.Items[1].Installments || !list.Items[1].SellerSignsUp {
		t.Errorf("providers = %+v", list.Items)
	}
}

func TestStripe_SellerWithoutBalance(t *testing.T) {
	w := api.New(t)
	s := newStripeShop(w)
	intent := w.Checkout(s, api.NewCard(s.Seller, "order-1", "pm_1"))
	w.Receive()
	w.Stripe.Fail(stripe.OpRefund, script.Failure{Status: http.StatusBadRequest, Message: "Insufficient balance"})
	w.Refund(intent, api.Object{"idempotency_key": "1"}).Problem(http.StatusBadRequest, "provider-rejected")
	w.RunJob("payment.sweep", nil)
	api.WantEvents(t, w, "payment.succeeded", "refund.failed")
}

// A Pix's refund is pending at first, and Stripe already calls the payment
// refunded. It ends some seconds later.
func TestStripe_PixRefund(t *testing.T) {
	for _, end := range []struct {
		name, status string
		events       []string
		payment      models.IntentStatus
	}{
		{"done", "succeeded", []string{"refund.succeeded", "payment.refunded"}, models.IntentStatusRefunded},
		{"failed", "failed", []string{"refund.failed"}, models.IntentStatusSucceeded},
	} {
		t.Run(end.name, func(t *testing.T) {
			w := api.New(t)
			s := newStripeShop(w)
			intent := w.Checkout(s, api.NewPix(s.Seller, "order-1"))
			stripeOutcome(w, intent, stripe.Approved)
			w.Receive()
			var refund models.Refund
			w.Refund(intent, api.Object{"idempotency_key": "1"}).Into(http.StatusCreated, &refund)
			w.Receive() // charge.refunded, too early
			if got := w.Intent(intent.ID.String()); refund.Status != models.RefundStatusPending || got.Status != models.IntentStatusSucceeded {
				t.Fatalf("refund = %s and payment = %s, want pending and still paid", refund.Status, got.Status)
			}
			before := len(w.App.Events())

			w.Stripe.EndRefunds(intent.TransactionID(), end.status)
			w.Receive()
			w.Jobs.Work(t, "refund.check")
			w.Receive()
			if got := w.App.Events()[before:]; !slices.Equal(got, end.events) {
				t.Errorf("events = %v, want %v, once", got, end.events)
			}
			if got := w.Intent(intent.ID.String()).Status; got != end.payment {
				t.Errorf("payment = %s, want %s", got, end.payment)
			}
		})
	}
}

// signedByStripe signs a body the way Stripe does.
func signedByStripe(secret string, body []byte, out *[]byte, at time.Time) http.Header {
	ts := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "." + string(body)))
	*out = body
	return http.Header{"Stripe-Signature": {"t=" + ts + ",v1=" + hex.EncodeToString(mac.Sum(nil))}}
}
