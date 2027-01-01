package identityxtest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"lib/oauth"
)

// Google answers for Google in one test, which starts the app with its
// Addresses.
type Google struct {
	server  *httptest.Server
	account atomic.Pointer[googleAccount]
}

// googleAccount is how Google describes who signed in.
type googleAccount struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	VerifiedEmail bool   `json:"verified_email"`
}

// StartGoogle stops it when the test ends.
func StartGoogle(tb testing.TB) *Google {
	tb.Helper()
	g := &Google{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, map[string]any{"access_token": "google-access", "token_type": "Bearer", "expires_in": 3600})
	})
	mux.HandleFunc("GET /userinfo", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, g.account.Load())
	})
	g.server = httptest.NewServer(mux)
	tb.Cleanup(g.server.Close)
	return g
}

// As is who signs in with Google from now on.
func (g *Google) As(id, email string) {
	g.account.Store(&googleAccount{ID: id, Email: email, VerifiedEmail: true})
}

// Addresses are for Config.OAuthAddresses.
func (g *Google) Addresses() map[string]oauth.Addresses {
	return map[string]oauth.Addresses{"google": {
		Auth:     g.server.URL + "/auth",
		Token:    g.server.URL + "/token",
		Userinfo: g.server.URL + "/userinfo",
	}}
}

func answer(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}
