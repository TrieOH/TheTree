package mercadopago

import (
	"bytes"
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

	t     *testing.T
	token string
	keys  int
}

func newFake(t *testing.T) *fake {
	t.Helper()
	f := &fake{Server: New(App{ClientID: "app", ClientSecret: "secret", RedirectURI: "https://payssage.test/callback"}), t: t}
	f.OnWebhook = func(script.Webhook) {}
	f.token = f.connect()
	return f
}

func (f *fake) connect() string {
	f.t.Helper()
	pair := f.call("POST", "/oauth/token", map[string]any{
		"client_id": "app", "client_secret": "secret", "grant_type": "authorization_code", "code": f.Approve(7),
	}, http.StatusOK)
	return pair["access_token"].(string)
}

func (f *fake) call(method, path string, body map[string]any, want int) (out map[string]any) {
	f.t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequestWithContext(f.t.Context(), method, path, bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+f.token)
	f.keys++
	req.Header.Set("X-Idempotency-Key", strconv.Itoa(f.keys))
	rec := httptest.NewRecorder()
	f.ServeHTTP(rec, req)
	if rec.Code != want {
		f.t.Fatalf("%s %s = %d, want %d: %s", method, path, rec.Code, want, rec.Body)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func (f *fake) pay() (path string) {
	f.t.Helper()
	p := f.call("POST", "/v1/payments", map[string]any{
		"transaction_amount": 1.0, "application_fee": 0.05, "payment_method_id": "master", "token": "card-" + strconv.Itoa(f.keys),
	}, http.StatusCreated)
	return "/v1/payments/" + strconv.FormatInt(int64(p["id"].(float64)), 10)
}

func (f *fake) cutRefunded(path string) any {
	f.t.Helper()
	charges := f.call("GET", path, nil, http.StatusOK)["charges_details"].([]any)
	return charges[1].(map[string]any)["amounts"].(map[string]any)["refunded"]
}

// The same numbers as the real sale of 2026-12-23: 40% back returned R$ 0.02
// of a R$ 0.05 cut.
func TestRefunds(t *testing.T) {
	f := newFake(t)
	path := f.pay()
	f.call("POST", path+"/refunds", map[string]any{"amount": 0.4}, http.StatusCreated)
	if got := f.cutRefunded(path); got != 0.02 {
		t.Errorf("cut returned = %v, want 0.02", got)
	}
	f.call("POST", path+"/refunds", map[string]any{"amount": 0.61}, http.StatusBadRequest)
	f.call("POST", path+"/refunds", map[string]any{}, http.StatusCreated)
	if got := f.cutRefunded(path); got != 0.05 {
		t.Errorf("cut returned = %v, want 0.05", got)
	}
	f.call("POST", path+"/refunds", map[string]any{}, http.StatusBadRequest)
}

func TestRefund_AnswersAnErrorAndStillHappens(t *testing.T) {
	f := newFake(t)
	path := f.pay()
	f.Fail(OpRefund, script.Failure{Status: http.StatusTooManyRequests, AfterDoing: true})
	f.call("POST", path+"/refunds", map[string]any{}, http.StatusTooManyRequests)
	if got := f.call("GET", path, nil, http.StatusOK)["status"]; got != "refunded" {
		t.Errorf("status = %v, want refunded", got)
	}
}

func TestCancel_OnlyWhatIsNotPaid(t *testing.T) {
	f := newFake(t)
	f.Next(InReview)
	open := f.pay()
	f.call("PUT", open, map[string]any{"status": "cancelled"}, http.StatusOK)
	f.call("PUT", open, map[string]any{"status": "cancelled"}, http.StatusOK)
	f.call("PUT", f.pay(), map[string]any{"status": "cancelled"}, http.StatusBadRequest)
}

// As seen in the lab: each connection has its own tokens, and disconnecting
// ends all of them.
func TestTokens_OnePairPerConnection(t *testing.T) {
	f := newFake(t)
	path := f.pay()
	first := f.token
	second := f.connect()
	for _, token := range []string{first, second} {
		f.token = token
		f.call("GET", path, nil, http.StatusOK)
	}
	f.Disconnect(7, "app")
	for _, token := range []string{first, second} {
		f.token = token
		f.call("GET", path, nil, http.StatusUnauthorized)
	}
}

func TestTokens_RenewingReplacesOnlyThatPair(t *testing.T) {
	f := newFake(t)
	path, other := f.pay(), f.token
	token := func(grant, name string, value any) map[string]any {
		return f.call("POST", "/oauth/token", map[string]any{"client_id": "app", "client_secret": "secret", "grant_type": grant, name: value}, http.StatusOK)
	}
	first := token("authorization_code", "code", f.Approve(7))
	renewed := token("refresh_token", "refresh_token", first["refresh_token"])
	for access, want := range map[any]int{first["access_token"]: http.StatusUnauthorized, renewed["access_token"]: http.StatusOK, other: http.StatusOK} {
		f.token = access.(string)
		f.call("GET", path, nil, want)
	}
}

func TestConsentPage(t *testing.T) {
	f := newFake(t)
	q := url.Values{"client_id": {"app"}, "state": {"s1"}, "redirect_uri": {"https://payssage.test/callback"}}
	rec := httptest.NewRecorder()
	f.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/authorization?"+q.Encode(), nil))
	if !strings.Contains(rec.Body.String(), `value="s1"`) {
		t.Fatalf("page = %s", rec.Body)
	}
	for answer, want := range map[string]string{"yes": "code=TG-", "no": "error=access_denied"} {
		q.Set("approve", answer)
		q.Set("seller", "7")
		rec = httptest.NewRecorder()
		f.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/authorization/answer?"+q.Encode(), nil))
		if to := rec.Header().Get("Location"); !strings.Contains(to, want) || !strings.Contains(to, "state=s1") {
			t.Errorf("%s: redirected to %q, want %s", answer, to, want)
		}
	}
}
