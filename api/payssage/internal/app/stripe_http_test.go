package app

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

	libjobs "github.com/TrieOH/ts/kit/jobs"

	"payssage/internal/fakes/script"
	"payssage/internal/fakes/stripe"
	"payssage/internal/features/intents"
	"payssage/models"
)

// newStripeShop is a wallet on the client's own Stripe platform, with a
// seller who finished the sign-up.
func (w *world) newStripeShop() shop {
	w.t.Helper()
	s := w.stripeWallet()
	s.seller = w.stripeSeller(s, "yes")
	w.listen(s.wallet)
	return s
}

func (w *world) stripeWallet() shop {
	w.t.Helper()
	s := shop{wallet: w.id(w.call("POST", "/wallets", object{"name": "stripe"}))}
	app := stripe.App{SecretKey: "sk_live_1", ClientID: "ca_1", WebhookSecret: "whsec_1"}
	w.stripe.AddApp(app)
	w.stripe.AddApp(stripe.App{SecretKey: "sk_test_1", ClientID: "ca_test_1", WebhookSecret: "whsec_t"})
	var c models.Collector
	w.call("POST", "/wallets/"+s.wallet+"/collectors", object{
		"provider": "stripe", "name": "platform", "client_id": app.ClientID, "client_secret": app.SecretKey, "webhook_secret": app.WebhookSecret, "public_key": "pk_live_1",
		"sandbox": object{"client_id": "ca_test_1", "client_secret": "sk_test_1", "webhook_secret": "whsec_t", "public_key": "pk_test_1"},
	}).into(http.StatusCreated, &c)
	app.WebhookURL = strings.TrimPrefix(c.WebhookURL, "http://payssage.test")
	w.stripe.AddApp(app)
	w.stripe.AddApp(stripe.App{SecretKey: "sk_test_1", ClientID: "ca_test_1", WebhookSecret: "whsec_t", WebhookURL: strings.TrimPrefix(c.SandboxWebhookURL, "http://payssage.test")})
	w.call("PATCH", "/wallets/"+s.wallet+"/fee", object{"fee_bps": 500}).is(http.StatusNoContent)
	return s
}

// stripeSeller takes a seller through Stripe's sign-up page and back.
func (w *world) stripeSeller(s shop, done string) string {
	w.t.Helper()
	var page string
	w.call("POST", "/providers/stripe/connect", object{
		"flow": "seller", "wallet_id": s.wallet, "final_redirect_url": "https://app.test/done", "reference": "organizer-7",
		"business": object{"type": "person", "name": "Example events", "category": "7922"},
	}).into(http.StatusOK, &page)
	w.finishSignUp(page, done)
	sellers := w.sellers(s.wallet)
	return sellers[len(sellers)-1].ID.String()
}

func (w *world) finishSignUp(page, done string) {
	w.t.Helper()
	browser := &world{t: w.t, handler: w.stripe}
	back := browser.send("GET", strings.TrimPrefix(page, "http://stripe.test")+"?done="+done, nil, http.Header{}).Header.Get("Location")
	home := w.send("GET", strings.TrimPrefix(back, "http://payssage.test"), nil, http.Header{})
	home.is(http.StatusFound)
	if to := home.Header.Get("Location"); to != "https://app.test/done" {
		w.t.Fatalf("the browser ends at %q", to)
	}
}

func (w *world) stripeOutcome(intent models.Intent, o stripe.Outcome) {
	w.t.Helper()
	err := w.stripe.Set(intent.TransactionID(), o)
	if err != nil {
		w.t.Fatal(err)
	}
}

// The same requests as on MercadoPago, and the same answers: an app doesn't
// know which provider it's on.
func TestStripe_CardSaleAndRefunds(t *testing.T) {
	w := newWorld(t)
	s := w.newStripeShop()
	intent := w.newOrder(s)
	if intent.Status != models.IntentStatusSucceeded || intent.Provider != "stripe" {
		t.Fatalf("intent = %s on %s", intent.Status, intent.Provider)
	}
	sent := w.stripe.Requests("POST", "/v1/payment_intents")[0]
	if sent.Body["application_fee_amount"] != "250" || sent.Header.Get("Stripe-Account") == "" || sent.Header.Get("Idempotency-Key") != intent.ID.String() {
		t.Errorf("sent %v on account %q", sent.Body, sent.Header.Get("Stripe-Account"))
	}
	w.receive()
	paid := w.intent(intent.ID.String())
	if paid.FeeReceivedCents == nil || *paid.FeeReceivedCents != 250 || paid.PaidAt == nil {
		t.Errorf("fee received = %v, paid at %v", paid.FeeReceivedCents, paid.PaidAt)
	}

	var refund models.Refund
	w.refund(intent, object{"items": []object{{"item_id": intent.Items[0].ID, "quantity": 1}}, "idempotency_key": "1"}).into(http.StatusCreated, &refund)
	w.refund(intent, object{"idempotency_key": "2"}).is(http.StatusCreated)
	w.receive()
	paid = w.intent(intent.ID.String())
	if paid.Status != models.IntentStatusRefunded || paid.RefundedCents != 5000 || paid.FeeRefundedCents != 250 {
		t.Errorf("payment = %s, %d refunded, %d of the cut", paid.Status, paid.RefundedCents, paid.FeeRefundedCents)
	}
	wantEvents(t, w, "payment.succeeded", "refund.succeeded", "refund.succeeded", "payment.refunded")
}

// Stripe lists our cut of a Pix only some seconds after it's paid.
func TestStripe_Pix(t *testing.T) {
	w := newWorld(t)
	s := w.newStripeShop()
	body := newPix(s.seller, "order-1")
	body["expires_at"] = time.Now().Add(10 * time.Minute)
	intent := w.checkout(s, body)
	if intent.Pix == nil || intent.Pix.QRCode == "" || intent.Pix.ExpiresAt == nil {
		t.Fatalf("pix = %+v", intent.Pix)
	}
	w.receive()
	w.stripeOutcome(intent, stripe.Approved)
	w.receive()
	if got := w.intent(intent.ID.String()); got.Status != models.IntentStatusSucceeded || got.FeeReceivedCents != nil {
		t.Fatalf("payment = %s with a cut of %v, want paid, and the cut not known yet", got.Status, got.FeeReceivedCents)
	}
	w.jobs.run(t, "payment.check")
	if got := w.intent(intent.ID.String()); got.FeeReceivedCents == nil || *got.FeeReceivedCents != 250 {
		t.Errorf("cut = %v after the check, want 250", got.FeeReceivedCents)
	}
	wantEvents(t, w, "payment.pending", "payment.succeeded")
}

func TestStripe_DeadlineAndLostAnswer(t *testing.T) {
	w := newWorld(t)
	s := w.newStripeShop()
	open := w.checkout(s, newPix(s.seller, "open"))
	w.passDeadline(open)
	if got := w.intent(open.ID.String()).Status; got != models.IntentStatusCancelled {
		t.Errorf("payment past its deadline = %s, want cancelled", got)
	}

	for range 12 {
		w.stripe.Fail(stripe.OpCreate, script.Failure{Drop: true, AfterDoing: true})
	}
	if got := w.checkout(s, newCard(s.seller, "lost", "pm_1")).Status; got != models.IntentStatusSucceeded {
		t.Errorf("payment whose answer was lost = %s, want succeeded", got)
	}
	if n := len(w.stripe.Payments(w.sellers(s.wallet)[0].ProviderUserID)); n != 2 {
		t.Errorf("%d payments at Stripe, want 2", n)
	}
}

func TestStripe_Refusals(t *testing.T) {
	w := newWorld(t)
	s := w.newStripeShop()
	for outcome, want := range map[stripe.Outcome]models.IntentStatusDetail{
		stripe.NoMoney: models.StatusDetailInsufficientFunds, stripe.WrongCode: models.StatusDetailInvalidSecurityCode,
		stripe.OldCard: models.StatusDetailExpiredCard, stripe.Declined: models.StatusDetailOther,
	} {
		w.stripe.Next(outcome)
		body := newCard(s.seller, string(outcome), "pm_1")
		body["buyer"] = object{"email": string(outcome) + "@example.com", "document": "12345678909"[:10] + strconv.Itoa(len(outcome)%10)}
		got := w.checkout(s, body)
		if got.Status != models.IntentStatusRejected || *got.StatusDetail != want || len(got.NextSteps) == 0 {
			t.Errorf("%s = %s, %v, next %v", outcome, got.Status, *got.StatusDetail, got.NextSteps)
		}
	}
	body := newCard(s.seller, "parts", "pm_1")
	body["card"].(object)["installments"] = 3
	w.call("POST", "/wallets/"+s.wallet+"/intents", body).problem(http.StatusBadRequest, "no-installments")
}

func TestStripe_ThreeDSecure(t *testing.T) {
	w := newWorld(t)
	s := w.newStripeShop()
	w.stripe.Next(stripe.NeedsBank)
	body := newCard(s.seller, "order-1", "pm_1")
	body["card"].(object)["return_url"] = "https://app.test/back"
	intent := w.checkout(s, body)
	if a := intent.NextAction; a == nil || a.Type != "three_d_secure" || a.URL == "" {
		t.Fatalf("next_action = %+v, want the bank's page", a)
	}
	if got := w.stripe.Requests("POST", "/v1/payment_intents")[0].Body["return_url"]; got != "https://app.test/back" {
		t.Errorf("return_url = %v", got)
	}
	w.stripeOutcome(intent, stripe.Approved)
	w.receive()
	if got := w.intent(intent.ID.String()); got.Status != models.IntentStatusSucceeded || got.NextAction != nil {
		t.Errorf("payment = %s, next_action %+v", got.Status, got.NextAction)
	}
}

// Stripe's dispute webhook doesn't carry our ID: it's found by the payment.
func TestStripe_Dispute(t *testing.T) {
	w := newWorld(t)
	s := w.newStripeShop()
	intent := w.checkout(s, newCard(s.seller, "order-1", "pm_1"))
	w.receive()
	w.stripeOutcome(intent, stripe.Disputed)
	w.receive()
	if got := w.disputes(intent); len(got) != 1 || got[0].Status != models.DisputeStatusOpened || got[0].RespondBy == nil || got[0].Reason != "fraudulent" {
		t.Fatalf("disputes = %+v", got)
	}
	w.stripeOutcome(intent, stripe.Lost)
	w.receive()
	if got := w.intent(intent.ID.String()).Status; got != models.IntentStatusChargedBack {
		t.Errorf("payment = %s, want charged_back", got)
	}
}

// Leaving the sign-up halfway: the seller can't sell, and goes on with the
// same account later.
func TestStripe_SignUp(t *testing.T) {
	w := newWorld(t)
	s := w.stripeWallet()
	w.listen(s.wallet)
	s.seller = w.stripeSeller(s, "no")
	seller := w.sellers(s.wallet)[0]
	if seller.Connected || seller.Ready {
		t.Fatalf("seller = %+v, want not ready", seller)
	}
	w.call("POST", "/wallets/"+s.wallet+"/intents", newCard(s.seller, "order-1", "pm_1")).problem(http.StatusConflict, "seller-not-connected")

	var page string
	w.call("POST", "/providers/stripe/connect", object{"flow": "seller", "wallet_id": s.wallet, "seller_id": s.seller, "final_redirect_url": "https://app.test/done"}).into(http.StatusOK, &page)
	w.finishSignUp(page, "yes")
	w.receive()
	after := w.sellers(s.wallet)
	if len(after) != 1 || !after[0].Connected || after[0].ProviderUserID != seller.ProviderUserID || !slices.Contains(after[0].Methods, models.PaymentMethodPix) {
		t.Errorf("sellers = %+v, want the same one, ready, with Pix", after)
	}
	events := w.app.eventsAbout(true)
	if events[0] != "seller.signing_up" || !slices.Contains(events, "seller.connected") {
		t.Errorf("events = %v", events)
	}
	if n := len(w.stripe.Requests("POST", "/v1/accounts")); n != 1 {
		t.Errorf("%d accounts were made, want 1", n)
	}
}

func TestStripe_Disconnecting(t *testing.T) {
	w := newWorld(t)
	s := w.newStripeShop()
	open := w.checkout(s, newPix(s.seller, "open"))
	w.call("POST", "/providers/stripe/revoke", object{"flow": "seller", "id": s.seller}).is(http.StatusNoContent)
	if got := w.intent(open.ID.String()).Status; got != models.IntentStatusCancelled {
		t.Errorf("open payment = %s, want cancelled", got)
	}
	if n := len(w.stripe.Requests("POST", "/oauth/deauthorize")); n != 1 {
		t.Errorf("disconnected %d times at Stripe, want once", n)
	}
}

// Sandbox is Stripe's own test mode, with the platform's test keys.
func TestStripe_Sandbox(t *testing.T) {
	w := newWorld(t)
	s := w.newStripeShop()
	w.switchSandbox(s.wallet, true)
	w.call("POST", "/wallets/"+s.wallet+"/intents", newPix(s.seller, "order-1")).problem(http.StatusConflict, "seller-not-connected")
	test := shop{wallet: s.wallet, seller: w.stripeSeller(s, "yes")}
	intent := w.checkout(test, newCard(test.seller, "order-1", "pm_1"))
	if !intent.Sandbox {
		t.Error("the payment isn't marked as sandbox")
	}
	w.receive()
	for _, r := range w.stripe.Requests("POST", "/v1/payment_intents") {
		if r.Header.Get("Authorization") != "Bearer sk_test_1" {
			t.Error("a real key was used in sandbox")
		}
	}
	if w.app.last()["sandbox"] != true {
		t.Errorf("event = %v, want sandbox", w.app.last())
	}
}

// Stripe's messages have the buyer in them. None of it is saved or sent on.
func TestStripe_WebhooksKeepNoBuyer(t *testing.T) {
	w := newWorld(t)
	s := w.newStripeShop()
	intent := w.checkout(s, newPix(s.seller, "order-1"))
	hook := w.hooks[len(w.hooks)-1]
	hook.Header = signedByStripe("whsec_1", []byte(strings.Replace(string(hook.Body), `"object":"payment_intent"`, `"object":"payment_intent","receipt_email":"private@example.com"`, 1)), &hook.Body, time.Now())
	w.hooks = []script.Webhook{hook}
	w.receive()
	var kept string
	err := w.pool.QueryRow(t.Context(), `SELECT payload::text FROM webhook_events WHERE intent_id = $1`, intent.ID).Scan(&kept)
	if err != nil || strings.Contains(kept, "private@example.com") {
		t.Errorf("kept %s (%v)", kept, err)
	}

	hook.Header = signedByStripe("whsec_1", hook.Body, &hook.Body, time.Now().Add(-time.Hour))
	w.send("POST", hook.URL, hook.Body, hook.Header).problem(http.StatusUnauthorized, "webhook-signature-mismatch")
}

func TestProviders_SayWhatTheyCanDo(t *testing.T) {
	w := newWorld(t)
	var list struct{ Items []models.ProviderCapabilities }
	w.call("GET", "/providers", nil).into(http.StatusOK, &list)
	if len(list.Items) != 2 || !list.Items[0].Installments || list.Items[1].Installments || !list.Items[1].SellerSignsUp {
		t.Errorf("providers = %+v", list.Items)
	}
}

func TestStripe_SellerWithoutBalance(t *testing.T) {
	w := newWorld(t)
	s := w.newStripeShop()
	intent := w.checkout(s, newCard(s.seller, "order-1", "pm_1"))
	w.receive()
	w.stripe.Fail(stripe.OpRefund, script.Failure{Status: http.StatusBadRequest, Message: "Insufficient balance"})
	w.refund(intent, object{"idempotency_key": "1"}).problem(http.StatusBadRequest, "provider-rejected")
	w.runJob(libjobs.New(intents.SweepJob, nil))
	wantEvents(t, w, "payment.succeeded", "refund.failed")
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
			w := newWorld(t)
			s := w.newStripeShop()
			intent := w.checkout(s, newPix(s.seller, "order-1"))
			w.stripeOutcome(intent, stripe.Approved)
			w.receive()
			var refund models.Refund
			w.refund(intent, object{"idempotency_key": "1"}).into(http.StatusCreated, &refund)
			w.receive() // charge.refunded, too early
			if got := w.intent(intent.ID.String()); refund.Status != models.RefundStatusPending || got.Status != models.IntentStatusSucceeded {
				t.Fatalf("refund = %s and payment = %s, want pending and still paid", refund.Status, got.Status)
			}
			before := len(w.app.events())

			w.stripe.EndRefunds(intent.TransactionID(), end.status)
			w.receive()
			w.jobs.run(t, "refund.check")
			w.receive()
			if got := w.app.events()[before:]; !slices.Equal(got, end.events) {
				t.Errorf("events = %v, want %v, once", got, end.events)
			}
			if got := w.intent(intent.ID.String()).Status; got != end.payment {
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
