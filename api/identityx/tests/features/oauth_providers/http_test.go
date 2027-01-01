package oauth_providers_test

import (
	"net/http"
	"strings"
	"testing"
	"uuid"

	"IdentityX/internal/testsetup/api"
)

// callback finishes a sign-in with Google.
func callback(t *testing.T, f *api.API, state string) (status int, body string) {
	t.Helper()
	rec := f.Do(t, http.MethodGet, "/auth/google/callback?code=c&state="+state, "", "")
	return rec.Code, rec.Body.String()
}

func TestAStateIsForOneSignIn(t *testing.T) {
	f := api.New(t)
	f.Provider.As("ana-google", "ana@example.com")
	late := f.SignInState(t, "google", nil)
	f.Exec(`UPDATE oauth_login_states SET expires_at = NOW() - INTERVAL '1 hour'`)
	for want, state := range map[string]string{
		"oauth-state-not-found": "made-up", "oauth-state-mismatch": f.SignInState(t, "github", nil), "oauth-state-expired": late,
	} {
		if status, body := callback(t, f, state); status != http.StatusBadRequest || !strings.Contains(body, want) {
			t.Errorf("got %d %s, want %s", status, body, want)
		}
	}
}

// The same Google account is another person in each place it signs in to, and
// keeps the token of the last time.
func TestAProviderAccountIsAnotherPersonInEachPlace(t *testing.T) {
	f := api.New(t)
	f.Provider.As("ana-google", "ana@example.com")
	ids := map[uuid.UUID]bool{}
	for _, project := range []*uuid.UUID{nil, &f.App.ID} {
		first := f.Introspect(t, api.DecodeTokens(t, f.OauthSignIn(t, project), http.StatusCreated).AccessToken).Sub
		if (first.ProjectID == nil) != (project == nil) {
			t.Errorf("signed in to %v as %+v", project, first)
		}
		f.Exec(`UPDATE actor_external_identities SET encrypted_access_token = 'old'`)
		again := f.Introspect(t, api.DecodeTokens(t, f.OauthSignIn(t, project), http.StatusCreated).AccessToken).Sub
		if again.ID != first.ID {
			t.Error("signing in again made another account")
		}
		if n := f.Database.Count(t, `actor_external_identities WHERE actor_id = $1 AND encrypted_access_token = 'old'`, first.ID); n != 0 {
			t.Error("the provider's new token wasn't kept")
		}
		ids[first.ID] = true
	}
	if len(ids) != 2 {
		t.Error("the platform and the project share an account")
	}
}
