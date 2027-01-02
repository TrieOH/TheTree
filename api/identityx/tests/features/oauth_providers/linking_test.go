package oauth_providers_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"IdentityX/gen/db"
	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
)

func identities(t *testing.T, f *api.API, bearer string) []models.LinkedIdentity {
	t.Helper()
	rec := f.Do(t, http.MethodGet, "/auth/identities", bearer, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list identities: %d %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Items []models.LinkedIdentity `json:"items"`
	}
	api.Must(t, "decode identities", json.Unmarshal(rec.Body.Bytes(), &body))
	if strings.Contains(rec.Body.String(), "token") {
		t.Fatalf("identities must not expose tokens: %s", rec.Body.String())
	}
	return body.Items
}

// The gate refuses a password-less human everywhere but the allowlist.
func TestPasswordSetupGateAllowlist(t *testing.T) {
	f := api.New(t)
	f.Provider.As("google-gated", "gated@example.com")
	pair := api.DecodeTokens(t, f.OauthSignIn(t, nil), http.StatusCreated)

	api.WantProblem(t, f.Do(t, http.MethodGet, "/me/notifications", pair.AccessToken, ""), http.StatusForbidden, "password-setup-required")
	api.WantProblem(t, f.Do(t, http.MethodGet, "/auth/identities", pair.AccessToken, ""), http.StatusForbidden, "password-setup-required")
	api.WantProblem(t, f.Do(t, http.MethodPost, "/auth/change-password", pair.AccessToken, `{"current_password":"x","new_password":"S3curePassw0rd!"}`), http.StatusForbidden, "password-setup-required")

	if f.Introspect(t, pair.AccessToken).HasPassword {
		t.Fatal("introspect is allowlisted and reports has_password false")
	}
	refreshed := api.DecodeTokens(t, f.Do(t, http.MethodPost, "/auth/refresh", "", "", "Refresh-Token", pair.RefreshToken), http.StatusOK)
	if refreshed.HasPassword {
		t.Fatal("refresh is allowlisted and still reports has_password false")
	}
	if rec := f.Do(t, http.MethodPost, "/auth/logout", refreshed.AccessToken, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("logout is allowlisted, got %d %s", rec.Code, rec.Body.String())
	}
	other := api.DecodeTokens(t, f.OauthSignIn(t, nil), http.StatusCreated)
	if rec := f.Do(t, http.MethodPost, "/auth/logout-all", other.AccessToken, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("logout-all is allowlisted, got %d %s", rec.Code, rec.Body.String())
	}

	// A password set elsewhere frees a still-flagged token at once.
	time.Sleep(time.Second) // past logout-all's session cutoff second
	fresh := api.DecodeTokens(t, f.OauthSignIn(t, nil), http.StatusCreated)
	stale := api.DecodeTokens(t, f.OauthSignIn(t, nil), http.StatusCreated)
	api.DecodeTokens(t, f.Do(t, http.MethodPost, "/auth/set-password", fresh.AccessToken, `{"password":"S3curePassw0rd!"}`), http.StatusOK)
	if rec := f.Do(t, http.MethodGet, "/me/export", stale.AccessToken, ""); rec.Code != http.StatusOK {
		t.Fatalf("a flagged token must pass once the password exists, got %d %s", rec.Code, rec.Body.String())
	}
	if !f.Introspect(t, stale.AccessToken).HasPassword {
		t.Fatal("introspect must re-read a flagged token's actor")
	}
}

// Explicit linking: list, link, idempotent relink, the CSRF and ownership
// guards, and unlinking with its last-sign-in-method guard.
func TestExplicitIdentityLinking(t *testing.T) {
	f := api.New(t)
	email := "linker@example.com"
	f.Register(t, email, "S3curePassw0rd!", nil)
	alice := api.DecodeTokens(t, f.Login(t, email, "S3curePassw0rd!", nil), http.StatusOK)
	f.Register(t, "bob@example.com", "S3curePassw0rd!", nil)
	bob := api.DecodeTokens(t, f.Login(t, "bob@example.com", "S3curePassw0rd!", nil), http.StatusOK)
	if len(identities(t, f, alice.AccessToken)) != 0 {
		t.Fatal("a password account starts with no linked provider")
	}

	// Link a provider account with an unrelated email.
	f.Provider.As("google-alice", "alice.personal@gmail.com")
	state := f.LinkState(t, alice.AccessToken)
	if rec := f.LinkCallback(t, "google", alice.AccessToken, state); rec.Code != http.StatusCreated {
		t.Fatalf("link: %d %s", rec.Code, rec.Body.String())
	}
	ids := identities(t, f, alice.AccessToken)
	if len(ids) != 1 || ids[0].Provider != models.GoogleIdentityProvider || ids[0].CreatedAt.IsZero() {
		t.Fatalf("want google linked, got %+v", ids)
	}
	// Signing in with it now reaches alice.
	signIn := api.DecodeTokens(t, f.OauthSignIn(t, nil), http.StatusCreated)
	aliceID := f.Introspect(t, alice.AccessToken).Sub.ID
	if f.Introspect(t, signIn.AccessToken).Sub.ID != aliceID {
		t.Fatal("the linked provider must sign in to alice")
	}
	// Relinking the same provider account is a no-op.
	if rec := f.LinkCallback(t, "google", alice.AccessToken, f.LinkState(t, alice.AccessToken)); rec.Code != http.StatusCreated {
		t.Fatalf("relink: %d %s", rec.Code, rec.Body.String())
	}

	// A state alice started cannot be redeemed by bob (forged redirect).
	stolen := f.LinkState(t, alice.AccessToken)
	api.WantProblem(t, f.LinkCallback(t, "google", bob.AccessToken, stolen), http.StatusBadRequest, "oauth-state-mismatch")
	// A sign-in state is not a link state, and a link state signs no one in.
	api.WantProblem(t, f.LinkCallback(t, "google", bob.AccessToken, f.SignInState(t, "google", nil)), http.StatusBadRequest, "oauth-state-mismatch")
	linkOnly := f.LinkState(t, bob.AccessToken)
	api.WantProblem(t, f.Do(t, http.MethodGet, "/auth/google/callback?code=c&state="+linkOnly, "", ""), http.StatusBadRequest, "oauth-state-mismatch")
	// A link state is bound to its provider too.
	api.WantProblem(t, f.LinkCallback(t, "github", bob.AccessToken, f.LinkState(t, bob.AccessToken)), http.StatusBadRequest, "oauth-state-mismatch")

	// Alice's google account cannot be linked to bob.
	api.WantProblem(t, f.LinkCallback(t, "google", bob.AccessToken, f.LinkState(t, bob.AccessToken)), http.StatusConflict, "identity-linked-to-another-account")
	// A second google account for alice is refused.
	f.Provider.As("google-alice-2", "alice.work@gmail.com")
	api.WantProblem(t, f.LinkCallback(t, "google", alice.AccessToken, f.LinkState(t, alice.AccessToken)), http.StatusConflict, "provider-already-linked")

	// Alice has a password, so she may unlink her only provider.
	if rec := f.Do(t, http.MethodDelete, "/auth/identities/google", alice.AccessToken, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("unlink: %d %s", rec.Code, rec.Body.String())
	}
	api.WantProblem(t, f.Do(t, http.MethodDelete, "/auth/identities/google", alice.AccessToken, ""), http.StatusNotFound, "not-found")

	// A password-less account keeps its last provider. The gate answers first,
	// unless the token is from when there was a password.
	f.Provider.As("google-carol", "carol@example.com")
	carol := api.DecodeTokens(t, f.OauthSignIn(t, nil), http.StatusCreated)
	api.WantProblem(t, f.Do(t, http.MethodDelete, "/auth/identities/google", carol.AccessToken, ""), http.StatusForbidden, "password-setup-required")
	for _, provider := range []string{"google", "github"} {
		_, err := f.DB.CreateExternalIdentity(t.Context(), db.CreateExternalIdentityParams{
			ActorID: f.ActorByEmail(t, "bob@example.com", nil).ID, Provider: models.OAuthProvider(provider), Subject: provider + "-bob",
		})
		api.Must(t, "link "+provider, err)
	}
	f.Exec(`UPDATE actors SET password_hash = NULL WHERE email = 'bob@example.com'`)
	if rec := f.Do(t, http.MethodDelete, "/auth/identities/github", bob.AccessToken, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("unlink one of two: %d %s", rec.Code, rec.Body.String())
	}
	api.WantProblem(t, f.Do(t, http.MethodDelete, "/auth/identities/google", bob.AccessToken, ""), http.StatusConflict, "last-sign-in-method")
}
