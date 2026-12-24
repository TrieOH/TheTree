package app

import (
	"net/http"
	"strings"
	"testing"

	libjobs "github.com/TrieOH/ts/kit/jobs"

	"payssage/internal/features/sellers"
	"payssage/models"
)

func (w *world) storedTokens(seller string) (stored string) {
	w.t.Helper()
	err := w.pool.QueryRow(w.t.Context(), `SELECT credentials::text FROM seller_connections WHERE seller_id = $1`, seller).Scan(&stored)
	if err != nil {
		w.t.Fatal(err)
	}
	return stored
}

// Tokens are stored encrypted, the ones from before are encrypted by the job,
// and both kinds charge.
func TestSellerTokens_AreEncrypted(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	if got := w.storedTokens(s.seller); strings.Contains(got, "access_token") {
		t.Fatalf("stored in the open: %s", got)
	}

	account := w.mp.Approve(9000000002)
	var pair map[string]any
	w.exchange("client-"+s.wallet, account, &pair)
	plain := `{"access_token":"` + pair["access_token"].(string) + `","refresh_token":"` + pair["refresh_token"].(string) + `","expires_at":"2099-01-01T00:00:00Z"}`
	_, err := w.pool.Exec(t.Context(), `UPDATE seller_connections SET credentials = $2 WHERE seller_id = $1`, s.seller, plain)
	if err != nil {
		t.Fatal(err)
	}
	w.checkout(s, newCard(s.seller, "order-1", "card-1"))

	_ = w.jobs.Enqueue(t.Context(), libjobs.New(sellers.SealJob, nil))
	w.jobs.run(t)
	if got := w.storedTokens(s.seller); strings.Contains(got, "access_token") {
		t.Fatalf("still in the open after the job: %s", got)
	}
	if got := w.checkout(s, newCard(s.seller, "order-2", "card-2")).Status; got != models.IntentStatusSucceeded {
		t.Errorf("status = %s, want succeeded", got)
	}
}

// exchange trades a code at the fake, as if Payssage weren't there.
func (w *world) exchange(clientID, code string, pair any) {
	w.t.Helper()
	direct := &world{t: w.t, handler: w.mp}
	direct.send("POST", "/oauth/token", object{
		"client_id": clientID, "client_secret": "secret-of-" + clientID, "grant_type": "authorization_code", "code": code,
	}, http.Header{}).into(http.StatusOK, pair)
}
