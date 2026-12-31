package sellers_test

import (
	"net/http"
	"strings"
	"testing"

	"lib/testing/apitest"
	"payssage/internal/testsetup/api"
	"payssage/models"

	libjobs "github.com/TrieOH/ts/kit/jobs"
)

func storedTokens(w *api.API, seller string) (stored string) {
	w.T.Helper()
	err := w.DB.Pool.QueryRow(w.T.Context(), `SELECT credentials::text FROM seller_connections WHERE seller_id = $1`, seller).Scan(&stored)
	if err != nil {
		w.T.Fatal(err)
	}
	return stored
}

// Tokens are stored encrypted, the ones from before are encrypted by the job,
// and both kinds charge.
func TestSellerTokens_AreEncrypted(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	if got := storedTokens(w, s.Seller); strings.Contains(got, "access_token") {
		t.Fatalf("stored in the open: %s", got)
	}

	account := w.MP.Approve(9000000002)
	var pair map[string]any
	exchange(w, "client-"+s.Wallet, account, &pair)
	plain := `{"access_token":"` + pair["access_token"].(string) + `","refresh_token":"` + pair["refresh_token"].(string) + `","expires_at":"2099-01-01T00:00:00Z"}`
	_, err := w.DB.Pool.Exec(t.Context(), `UPDATE seller_connections SET credentials = $2 WHERE seller_id = $1`, s.Seller, plain)
	if err != nil {
		t.Fatal(err)
	}
	w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))

	_ = w.Jobs.Enqueue(t.Context(), libjobs.New("sellers.seal", nil))
	w.Jobs.Work(t)
	if got := storedTokens(w, s.Seller); strings.Contains(got, "access_token") {
		t.Fatalf("still in the open after the job: %s", got)
	}
	if got := w.Checkout(s, api.NewCard(s.Seller, "order-2", "card-2")).Status; got != models.IntentStatusSucceeded {
		t.Errorf("status = %s, want succeeded", got)
	}
}

// exchange trades a code at the fake, as if Payssage weren't there.
func exchange(w *api.API, clientID, code string, pair any) {
	w.T.Helper()
	direct := apitest.To(w.T, w.MP)
	direct.Call("POST", "/oauth/token", api.Object{
		"client_id": clientID, "client_secret": "secret-of-" + clientID, "grant_type": "authorization_code", "code": code,
	}).Into(http.StatusOK, pair)
}
