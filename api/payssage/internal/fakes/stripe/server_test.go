package stripe

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"payssage/internal/fakes/script"
)

type fake struct {
	*Server

	t      *testing.T
	seller string
	calls  int
	hooks  []script.Webhook
}

func newFake(t *testing.T) *fake {
	t.Helper()
	f := &fake{Server: New("http://stripe.test", App{SecretKey: "sk", ClientID: "ca_1", WebhookSecret: "whsec"}), t: t}
	f.OnWebhook = func(h script.Webhook) { f.hooks = append(f.hooks, h) }
	f.seller = f.call("POST", "/v1/accounts", nil, http.StatusOK)["id"].(string)
	return f
}

func (f *fake) call(method, path string, params url.Values, want int) (out map[string]any) {
	f.t.Helper()
	req := httptest.NewRequestWithContext(f.t.Context(), method, path, strings.NewReader(params.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer sk")
	req.Header.Set("Stripe-Account", f.seller)
	f.calls++
	req.Header.Set("Idempotency-Key", strconv.Itoa(f.calls))
	rec := httptest.NewRecorder()
	f.ServeHTTP(rec, req)
	if rec.Code != want {
		f.t.Fatalf("%s %s = %d, want %d: %s", method, path, rec.Code, want, rec.Body)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func (f *fake) signUp() {
	f.t.Helper()
	page := f.call("POST", "/v1/account_links", url.Values{"account": {f.seller}, "return_url": {"https://back.test"}}, http.StatusOK)["url"].(string)
	f.call("GET", strings.TrimPrefix(page, "http://stripe.test")+"?done=yes", nil, http.StatusFound)
}

func (f *fake) pay(want int) map[string]any {
	f.t.Helper()
	return f.call("POST", "/v1/payment_intents", url.Values{
		"amount": {"5000"}, "application_fee_amount": {"250"}, "payment_method_types[0]": {"card"}, "payment_method": {"pm"},
	}, want)
}

func TestSellerHasToSignUpFirst(t *testing.T) {
	f := newFake(t)
	f.pay(http.StatusBadRequest)
	f.signUp()
	f.pay(http.StatusOK)
	f.call("POST", "/oauth/deauthorize", url.Values{"client_id": {"ca_1"}, "stripe_user_id": {f.seller}}, http.StatusOK)
	f.pay(http.StatusForbidden)
}

// The numbers of the recorded refunds: 2000 of 5000, then the rest.
func TestRefundsAndFee(t *testing.T) {
	f := newFake(t)
	f.signUp()
	id := f.pay(http.StatusOK)["id"].(string)
	part := url.Values{"payment_intent": {id}, "amount": {"2000"}, "refund_application_fee": {"true"}}
	f.call("POST", "/v1/refunds", part, http.StatusOK)
	charge := f.call("GET", "/v1/payment_intents/"+id, nil, http.StatusOK)["latest_charge"].(map[string]any)
	if fee := charge["application_fee"].(map[string]any); fee["amount_refunded"] != 100.0 || charge["amount_refunded"] != 2000.0 {
		t.Errorf("fee returned = %v of a refund of %v, want 100 of 2000", fee["amount_refunded"], charge["amount_refunded"])
	}
	f.call("POST", "/v1/refunds", url.Values{"payment_intent": {id}, "amount": {"4900"}}, http.StatusBadRequest)
	f.call("POST", "/v1/refunds", url.Values{"payment_intent": {id}}, http.StatusOK)
	f.call("POST", "/v1/refunds", url.Values{"payment_intent": {id}}, http.StatusBadRequest)
}

func TestRefusalsAndDisputes(t *testing.T) {
	f := newFake(t)
	f.signUp()
	f.Next(NoMoney)
	refused := f.pay(http.StatusPaymentRequired)["error"].(map[string]any)
	if refused["decline_code"] != "insufficient_funds" {
		t.Errorf("error = %v", refused)
	}
	id := f.pay(http.StatusOK)["id"].(string)
	err := f.Set(id, Disputed)
	if err != nil {
		t.Fatal(err)
	}
	last := string(f.hooks[len(f.hooks)-1].Body)
	if !strings.Contains(last, "charge.dispute.created") || strings.Contains(last, "intent_id\":\"") {
		t.Errorf("webhook = %s, want a dispute without our metadata", last)
	}
}
