package payssage

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"
)

// newTestClient spins an httptest server that records the last request and
// responds with a canned body, and returns the client pointed at it.
func newTestClient(t *testing.T, status int, response string) (*Client, func() *http.Request, func() string) {
	t.Helper()
	var captured *http.Request
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = r
		b := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(b)
		body = string(b)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(srv.Close)
	return New(Config{BaseURL: srv.URL, APIKey: "test-api-key"}), func() *http.Request { return captured }, func() string { return body }
}

func TestCreateWallet(t *testing.T) {
	walletID := uuid.New()
	ownerID := uuid.New()
	client, getReq, getBody := newTestClient(t, http.StatusCreated, `{
		"id": "`+walletID.String()+`", "owner_id": "`+ownerID.String()+`",
		"organization_id": null, "name": "event-slug", "sandbox": false,
		"fee_bps": 0, "collector_id": null, "created_at": "2026-08-01T00:00:00Z"
	}`)

	wallet, err := client.CreateWallet(context.Background(), CreateWalletRequest{Name: "event-slug"})
	if err != nil {
		t.Fatalf("CreateWallet: %v", err)
	}
	if wallet.ID != walletID {
		t.Fatalf("wallet id = %s, want %s", wallet.ID, walletID)
	}
	if wallet.Name != "event-slug" {
		t.Fatalf("wallet name = %q, want event-slug", wallet.Name)
	}
	if r := getReq(); r.Method != http.MethodPost || r.URL.Path != "/wallets" {
		t.Fatalf("got %s %s, want POST /wallets", r.Method, r.URL.Path)
	}
	if r := getReq(); r.Header.Get("X-API-Key") != "test-api-key" {
		t.Fatalf("X-API-Key header missing")
	}
	if !strings.Contains(getBody(), `"name":"event-slug"`) {
		t.Fatalf("body missing name: %s", getBody())
	}
}

func TestCreateWalletWithOrganization(t *testing.T) {
	orgID := uuid.New()
	client, _, getBody := newTestClient(t, http.StatusCreated, `{}`)
	_, err := client.CreateWallet(context.Background(), CreateWalletRequest{Name: "org-wallet", OrganizationID: &orgID})
	if err != nil {
		t.Fatalf("CreateWallet: %v", err)
	}
	if !strings.Contains(getBody(), `"organization_id":"`+orgID.String()+`"`) {
		t.Fatalf("body missing organization_id: %s", getBody())
	}
}

func TestSetWalletFee(t *testing.T) {
	walletID := uuid.New()
	client, getReq, getBody := newTestClient(t, http.StatusNoContent, "")
	err := client.SetWalletFee(context.Background(), walletID, 500)
	if err != nil {
		t.Fatalf("SetWalletFee: %v", err)
	}
	if r := getReq(); r.Method != http.MethodPatch || r.URL.Path != "/wallets/"+walletID.String()+"/fee" {
		t.Fatalf("got %s %s, want PATCH /wallets/%s/fee", r.Method, r.URL.Path, walletID)
	}
	if !strings.Contains(getBody(), `"fee_bps":500`) {
		t.Fatalf("body missing fee_bps: %s", getBody())
	}
}

func TestListWalletSellers(t *testing.T) {
	walletID := uuid.New()
	sellerID := uuid.New()
	client, getReq, _ := newTestClient(t, http.StatusOK, `{"items": [{
		"id": "`+sellerID.String()+`", "wallet_id": "`+walletID.String()+`",
		"provider": "mercado_pago", "provider_user_id": "12345",
		"created_at": "2026-08-01T00:00:00Z", "revoked_at": null
	}]}`)

	sellers, err := client.ListWalletSellers(context.Background(), walletID)
	if err != nil {
		t.Fatalf("ListWalletSellers: %v", err)
	}
	if len(sellers) != 1 || sellers[0].ID != sellerID || sellers[0].Provider != "mercado_pago" {
		t.Fatalf("unexpected sellers: %+v", sellers)
	}
	if r := getReq(); r.Method != http.MethodGet || r.URL.Path != "/wallets/"+walletID.String()+"/sellers" {
		t.Fatalf("got %s %s, want GET /wallets/%s/sellers", r.Method, r.URL.Path, walletID)
	}
}

func TestConnectProvider(t *testing.T) {
	walletID := uuid.New()
	client, getReq, getBody := newTestClient(t, http.StatusOK, `"https://auth.mercadopago.com/consent"`)

	url, err := client.ConnectProvider(context.Background(), "mercado_pago", ConnectProviderRequest{
		Flow:             OAuthFlowSeller,
		WalletID:         &walletID,
		FinalRedirectURL: "https://events.example/events/abc/payssage/oauth/callback",
	})
	if err != nil {
		t.Fatalf("ConnectProvider: %v", err)
	}
	if url != "https://auth.mercadopago.com/consent" {
		t.Fatalf("url = %q", url)
	}
	if r := getReq(); r.Method != http.MethodPost || r.URL.Path != "/providers/mercado_pago/connect" {
		t.Fatalf("got %s %s", r.Method, r.URL.Path)
	}
	var payload map[string]any
	err = json.Unmarshal([]byte(getBody()), &payload)
	if err != nil {
		t.Fatalf("body not json: %v", err)
	}
	if payload["flow"] != "seller" || payload["wallet_id"] != walletID.String() {
		t.Fatalf("unexpected payload: %s", getBody())
	}
	if _, ok := payload["provider_redirect_url"]; ok {
		t.Fatalf("provider_redirect_url must not be sent (D7): %s", getBody())
	}
	if payload["final_redirect_url"] != "https://events.example/events/abc/payssage/oauth/callback" {
		t.Fatalf("unexpected final_redirect_url: %s", getBody())
	}
}

func TestConnectProviderEscapesProvider(t *testing.T) {
	intentID := uuid.New()
	client, getReq, _ := newTestClient(t, http.StatusOK, `"ok"`)

	_, _ = client.ConnectProvider(context.Background(), "x/../../intents/"+intentID.String()+"/refund#", ConnectProviderRequest{Flow: OAuthFlowSeller})
	r := getReq()
	if r == nil {
		t.Fatal("no request sent")
	}
	if !strings.HasPrefix(r.URL.EscapedPath(), "/providers/") || !strings.HasSuffix(r.URL.EscapedPath(), "/connect") {
		t.Fatalf("provider escaped the path: %s", r.URL.EscapedPath())
	}
}

func TestConnectProviderRejectsDotProviders(t *testing.T) {
	for _, provider := range []string{"", ".", ".."} {
		client, getReq, _ := newTestClient(t, http.StatusOK, `"ok"`)
		_, err := client.ConnectProvider(context.Background(), provider, ConnectProviderRequest{Flow: OAuthFlowSeller})
		if err == nil {
			t.Fatalf("provider %q: expected error", provider)
		}
		if getReq() != nil {
			t.Fatalf("provider %q: request was sent", provider)
		}
	}
}

func TestAPIError(t *testing.T) {
	client, _, _ := newTestClient(t, http.StatusNotFound, `{"type":"https://api.payssage.test/problems/not-found","status":404,"title":"Not Found","detail":"wallet not found"}`)
	_, err := client.CreateWallet(context.Background(), CreateWalletRequest{Name: "x"})
	if err == nil {
		t.Fatal("want error")
	}
	if !IsNotFound(err) {
		t.Fatalf("IsNotFound(%v) = false", err)
	}
}
