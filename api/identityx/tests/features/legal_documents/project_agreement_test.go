package legal_documents_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"IdentityX/internal/testsetup/api"
)

// A project whose owner is late takes no social login either.
func TestOverdueAgreementRefusesSocialLogins(t *testing.T) {
	f := api.New(t)
	project := &f.App.ID
	owner, _ := f.SignUp(t, "boss@example.com")
	f.GiveProject(t, owner)
	f.Register(t, "user@example.com", api.Password, project)
	f.Provider.As("social", "social@example.com")
	api.DecodeTokens(t, f.OauthSignIn(t, project), http.StatusCreated)
	f.PublishAgreement(t, 1, time.Now().Add(-time.Minute))
	f.RequireLegal()

	refused := func(what string, rec *httptest.ResponseRecorder, withToken bool) {
		t.Helper()
		p := api.DecodeAs[api.OverdueProblem](t, rec, http.StatusForbidden)
		if !strings.HasSuffix(p.Type, "/project-agreement-overdue") || (p.Token != "") != withToken {
			t.Fatalf("%s: %s", what, rec.Body.String())
		}
	}
	f.Provider.As("social", "social@example.com")
	refused("social login", f.OauthSignIn(t, project), true)
	f.Provider.As("linker", "user@example.com")
	refused("social login to an existing account", f.OauthSignIn(t, project), true)
	f.Provider.As("newcomer", "newcomer@example.com")
	refused("social sign-up", f.OauthSignIn(t, project), false)
	if f.CountHumans(t, "newcomer@example.com", project) != 0 {
		t.Error("the newcomer got an account in a closed project")
	}
}
