package legal_documents_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"IdentityX/gen/db"
	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
)

// The agreement isn't one of the documents an account or a project has.
func TestAgreementIsOnlyThePlatforms(t *testing.T) {
	f := api.New(t)
	f.PublishAgreement(t, 1, time.Now().Add(-time.Hour))
	f.RequireLegal()
	f.Register(t, "free@example.com", api.Password, nil)
	rec := f.Do(t, http.MethodPost, "/auth/register", "", api.SignUpBody("ticker@example.com", `[{"document":"project_agreement","version":"1.0","accepted":true}]`))
	api.WantProblem(t, rec, http.StatusBadRequest, "document must be one of")
	api.WantProblem(t, f.Do(t, http.MethodGet, "/legal-documents/project_agreement", "", ""), http.StatusOK, `"version":"1.0"`)
	rec = f.Do(t, http.MethodGet, "/projects/"+f.App.ID.String()+"/legal-documents/project_agreement", "", "")
	api.WantProblem(t, rec, http.StatusBadRequest, "document must be one of")

	// Late or not, it never holds back an account.
	token := api.DecodeTokens(t, f.Login(t, "free@example.com", api.Password, nil), http.StatusOK).AccessToken
	api.WantProblem(t, f.Do(t, http.MethodGet, "/me/legal-documents", token, ""), http.StatusOK, `"items":[]`)
	api.WantProblem(t, f.Do(t, http.MethodGet, "/me/notifications", token, ""), http.StatusOK, "unread_count")
}

// A project whose owner is late takes no sign-in of any kind, lets people
// take their data and leave, and opens again as soon as the owner accepts.
func TestOverdueAgreementClosesTheProject(t *testing.T) {
	f := api.New(t)
	project := &f.App.ID
	owner, ownerToken := f.SignUp(t, "boss@example.com")
	f.GiveProject(t, owner)
	f.Register(t, "user@example.com", api.Password, project)
	f.Register(t, "leaver@example.com", api.Password, project)
	f.Provider.As("social", "social@example.com")
	api.DecodeTokens(t, f.OauthSignIn(t, project), http.StatusCreated)
	session := api.DecodeTokens(t, f.Login(t, "user@example.com", api.Password, project), http.StatusOK)
	f.PublishAgreement(t, 1, time.Now().Add(-time.Minute))

	// Nothing closes while the switch is off.
	api.DecodeTokens(t, f.Login(t, "user@example.com", api.Password, project), http.StatusOK)
	f.RequireLegal()
	standing := "/projects/" + project.String() + "/agreement"
	api.WantProblem(t, f.Do(t, http.MethodGet, standing, ownerToken, ""), http.StatusOK, `"state":"overdue"`)
	api.WantProblem(t, f.Do(t, http.MethodGet, standing, ownerToken, ""), http.StatusOK, `"sign_in_blocked":true`)

	refused := func(what string, rec *httptest.ResponseRecorder, withToken bool) api.OverdueProblem {
		t.Helper()
		p := api.DecodeAs[api.OverdueProblem](t, rec, http.StatusForbidden)
		if !strings.HasSuffix(p.Type, "/project-agreement-overdue") || (p.Token != "") != withToken {
			t.Fatalf("%s: %s", what, rec.Body.String())
		}
		return p
	}
	refused("login", f.Login(t, "user@example.com", api.Password, project), true)
	refresh := func() *httptest.ResponseRecorder {
		return f.Do(t, http.MethodPost, "/auth/refresh", "", "", "Refresh-Token", session.RefreshToken)
	}
	refused("refresh", refresh(), true)
	f.Provider.As("social", "social@example.com")
	refused("social login", f.OauthSignIn(t, project), true)
	f.Provider.As("linker", "user@example.com")
	refused("social login to an existing account", f.OauthSignIn(t, project), true)
	f.Provider.As("newcomer", "newcomer@example.com")
	refused("social sign-up", f.OauthSignIn(t, project), false)
	rec := f.Do(t, http.MethodPost, "/auth/register"+api.ScopeQuery(project), "", api.SignUpBody("late@example.com", "[]"))
	refused("sign-up", rec, false)
	for _, email := range []string{"newcomer@example.com", "late@example.com"} {
		if f.CountHumans(t, email, project) != 0 {
			t.Errorf("%s got an account in a closed project", email)
		}
	}
	// A wrong password learns nothing and gets nothing.
	api.WantProblem(t, f.Login(t, "user@example.com", "Wr0ngPassword!", project), http.StatusUnauthorized, "invalid-credentials")
	// The platform's own accounts, the owner's among them, aren't closed.
	api.DecodeTokens(t, f.Login(t, "boss@example.com", api.Password, nil), http.StatusOK)

	// Taking the data and leaving, and nothing else.
	leaving := refused("login", f.Login(t, "leaver@example.com", api.Password, project), true)
	if leaving.ExpiresIn != 900 {
		t.Errorf("the token lives %d seconds", leaving.ExpiresIn)
	}
	for _, route := range []string{"/me/notifications", "/auth/introspect", "/me/legal-documents"} {
		api.WantProblem(t, f.Do(t, http.MethodGet, route, leaving.Token, ""), http.StatusUnauthorized, "invalid-token")
	}
	api.WantProblem(t, f.Do(t, http.MethodPost, "/auth/change-password", leaving.Token, `{"current_password":"`+api.Password+`","new_password":"N3wPassw0rd!x"}`), http.StatusUnauthorized, "invalid-token")
	api.WantProblem(t, f.Do(t, http.MethodGet, "/me/export", leaving.Token, ""), http.StatusOK, "leaver@example.com")
	rec = f.Do(t, http.MethodPost, "/auth/deactivate", leaving.Token, `{}`)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("deactivate: %d %s", rec.Code, rec.Body.String())
	}
	api.WantProblem(t, f.Do(t, http.MethodGet, "/me/export", leaving.Token, ""), http.StatusUnauthorized, "")
	// Signing in would bring the account back, so a refused one must not.
	refused("login", f.Login(t, "leaver@example.com", api.Password, project), true)
	if f.Scalar(t, `SELECT (deactivated_at IS NOT NULL)::text FROM actors WHERE email = 'leaver@example.com'`) != "true" {
		t.Error("a refused sign-in reactivated the account")
	}

	// The session that couldn't be refreshed is still good once it's open.
	rec = f.Do(t, http.MethodPost, "/legal-documents/project_agreement/acceptances", ownerToken, `{"version":"1.0"}`)
	api.WantProblem(t, rec, http.StatusOK, `"source":"signed_in"`)
	api.DecodeTokens(t, refresh(), http.StatusOK)
	api.DecodeTokens(t, f.Login(t, "user@example.com", api.Password, project), http.StatusOK)
	api.WantProblem(t, f.Do(t, http.MethodGet, standing, ownerToken, ""), http.StatusOK, `"state":"accepted"`)
}

// The projects from before the agreement keep working through its first
// major, and a super admin's through all of them.
func TestWhoTheAgreementSpares(t *testing.T) {
	f := api.New(t)
	project := &f.App.ID
	owner, token := f.SignUp(t, "boss@example.com")
	f.GiveProject(t, owner)
	f.Exec(`UPDATE projects SET agreement_migrated_at = NOW() WHERE id = $1`, project)
	f.Register(t, "user@example.com", api.Password, project)
	f.RequireLegal()
	standing := func(want string) {
		t.Helper()
		api.WantProblem(t, f.Do(t, http.MethodGet, "/projects/"+project.String()+"/agreement", token, ""), http.StatusOK, `"state":"`+want+`"`)
	}
	signIn := func() *httptest.ResponseRecorder { return f.Login(t, "user@example.com", api.Password, project) }

	standing("migrated")
	f.PublishAgreement(t, 1, time.Now().Add(-time.Hour))
	standing("migrated")
	api.DecodeTokens(t, signIn(), http.StatusOK)
	if got := acceptances(t, f, owner.ID); len(got) != 0 {
		t.Errorf("the migration must not make an acceptance up: %v", got)
	}

	f.PublishAgreement(t, 2, time.Now().Add(time.Hour))
	standing("pending")
	api.DecodeTokens(t, signIn(), http.StatusOK)
	api.WantProblem(t, f.Do(t, http.MethodGet, "/me/legal-documents", token, ""), http.StatusOK, `"needs_acceptance":true`)
	api.WantProblem(t, f.Do(t, http.MethodGet, "/me/legal-documents", token, ""), http.StatusOK, `"blocked":false`)
	f.PublishAgreement(t, 3, time.Now().Add(-time.Second))
	standing("overdue")
	api.WantProblem(t, signIn(), http.StatusForbidden, "project-agreement-overdue")

	_, err := f.DB.GivePlatformRole(t.Context(), db.GivePlatformRoleParams{ActorID: owner.ID, Role: models.PlatformRoleSuperAdmin})
	api.Must(t, "super admin", err)
	standing("exempt")
	api.DecodeTokens(t, signIn(), http.StatusOK)
}
