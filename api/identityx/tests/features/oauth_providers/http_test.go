package oauth_providers_test

import (
	"net/http"
	"strings"
	"testing"
	"uuid"

	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
)

// callback finishes a sign-in with Google.
func callback(t *testing.T, f *api.API, state string) (status int, body string) {
	t.Helper()
	rec := f.Do(t, http.MethodGet, "/auth/google/callback?code=c&state="+state, "", "")
	return rec.Code, rec.Body.String()
}

// A project signs its users in with its own client, whose secret is sealed at
// rest.
func TestAProjectsOwnClient(t *testing.T) {
	f := api.New(t)
	owner := f.Person("owner@example.com")
	project := f.Project(owner, nil, "mine")
	admin := f.Person("admin@example.com")
	f.Join(api.ProjectPath(project, ""), owner, admin, models.InvitationRoleAdmin)
	path := api.ProjectPath(project, "/oauth-providers")
	google := api.Object{"provider": "google", "client_id": "client-id", "client_secret": "super-secret", "callback_url": "https://app.test/callback"}
	f.Person("stranger@example.com").Call(http.MethodPost, path, google).Problem(http.StatusForbidden, "insufficient-role")

	made := admin.Call(http.MethodPost, path, google).Read[models.ProjectOAuthProviders](http.StatusCreated)
	if !made.Enabled || made.ClientID != "client-id" {
		t.Errorf("made = %+v", made)
	}
	uses := func(secret string) {
		t.Helper()
		f.Provider.As("ana-google", "ana@example.com")
		api.DecodeTokens(t, f.OauthSignIn(t, &project.ID), http.StatusCreated)
		if got := f.Provider.Secret(); got != secret {
			t.Errorf("signed in with the secret %q, want %q", got, secret)
		}
		if stored := f.Scalar(t, `SELECT encrypted_client_secret FROM project_oauth_providers WHERE id = $1`, made.ID); strings.Contains(stored, secret) {
			t.Error("the secret is stored as it is")
		}
	}
	uses("super-secret")
	changed := admin.Call(http.MethodPatch, "/oauth-providers/"+made.ID.String(), api.Object{"client_secret": "new-secret"}).Read[models.ProjectOAuthProviders](http.StatusOK)
	if changed.ClientID != "client-id" {
		t.Errorf("changing the secret changed the client to %q", changed.ClientID)
	}
	uses("new-secret")
}

// A login page doesn't offer what a project turned off. Whoever already signs
// in with it still does.
func TestTurningAProviderOff(t *testing.T) {
	f := api.New(t)
	owner := f.AppOwner()
	offers := func(want string) {
		t.Helper()
		names := make([]string, 0, 2)
		for _, item := range f.Call(http.MethodGet, "/auth/oauth-providers"+api.ScopeQuery(&f.App.ID), nil).Read[struct {
			Items []models.OAuthProviderDiscoveryItem
		}](http.StatusOK).Items {
			names = append(names, string(item.Provider))
		}
		if got := strings.Join(names, " "); got != want {
			t.Errorf("offers %q, want %q", got, want)
		}
	}
	github := owner.Call(http.MethodPost, f.Path("/oauth-providers"), api.Object{
		"provider": "github", "client_id": "id", "client_secret": "s", "callback_url": "https://app.test/callback",
	}).ID()
	owner.Call(http.MethodPost, "/oauth-providers/"+github+"/disable", nil).Is(http.StatusOK)
	offers("google")

	f.Provider.As("ana-google", "ana@example.com")
	api.DecodeTokens(t, f.OauthSignIn(t, &f.App.ID), http.StatusCreated)
	google := f.Scalar(t, `SELECT id::text FROM project_oauth_providers WHERE provider = 'google'`)
	hers, somebodys := f.SignInState(t, "google", &f.App.ID), f.SignInState(t, "google", &f.App.ID)
	gone := f.SignInState(t, "google", &f.App.ID)
	owner.Call(http.MethodPost, "/oauth-providers/"+google+"/disable", nil).Is(http.StatusOK)
	offers("")

	if status, body := callback(t, f, hers); status != http.StatusCreated {
		t.Errorf("ana can't sign in: %d %s", status, body)
	}
	f.Provider.As("bia-google", "bia@example.com")
	if status, body := callback(t, f, somebodys); status != http.StatusForbidden || !strings.Contains(body, "provider-disabled") {
		t.Errorf("bia signs up: %d %s", status, body)
	}
	if n := f.CountHumans(t, "bia@example.com", &f.App.ID); n != 0 {
		t.Error("the refused sign-up made an account")
	}
	owner.Call(http.MethodDelete, "/oauth-providers/"+google, nil).Is(http.StatusNoContent)
	if status, body := callback(t, f, gone); status != http.StatusBadRequest || !strings.Contains(body, "provider-removed") || !strings.Contains(body, "contact the project") {
		t.Errorf("after it's removed: %d %s", status, body)
	}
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
