package legal_documents_test

// These still use testsetup/api: they sign in with Google, and its fake is there.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
)

// publishLegal publishes a version straight into the database. A nil project
// is the platform.
func publishLegal(t *testing.T, f *api.API, projectID *uuid.UUID, kind models.LegalDocumentKind, major, revision int) {
	t.Helper()
	_, err := f.DB.InsertLegalDocument(context.Background(), db.InsertLegalDocumentParams{
		ProjectID: projectID, Kind: kind, Major: major, Revision: revision,
		Change: models.LegalMajor, Summary: "Changed.", Content: "Text", ContentHash: "hash",
	})
	api.Must(t, "publish", err)
}

// acceptances is what the export of somebody's data says they accepted, and how.
func acceptances(t *testing.T, f *api.API, token string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, a := range f.As(token).Call(http.MethodGet, "/me/export", nil).Read[models.AccountDataExport](http.StatusOK).LegalAcceptances {
		out[string(a.Kind)+" "+a.Version.String()] = string(a.Source)
	}
	return out
}

// A social login asks for nothing; the new account accepts with its first
// password.
func TestOAuthAccountAcceptsAtSetPassword(t *testing.T) {
	f := api.New(t)
	f.RequireLegal()
	project := &f.App.ID
	publishLegal(t, f, project, models.LegalTerms, 1, 0)
	publishLegal(t, f, project, models.LegalPrivacyPolicy, 1, 0)

	f.Provider.As("legal-1", "social@example.com")
	out := api.DecodeTokens(t, f.OauthSignIn(t, project), http.StatusCreated)
	if got := acceptances(t, f, out.AccessToken); len(got) != 0 {
		t.Fatalf("a social login accepted %v", got)
	}

	rec := f.Do(t, http.MethodPost, "/auth/set-password", out.AccessToken, `{"password":"`+api.Password+`"}`)
	api.WantProblem(t, rec, http.StatusBadRequest, "legal-acceptance-required")
	if f.ActorByEmail(t, "social@example.com", project).PasswordHash != nil {
		t.Fatal("a refused set-password set the password")
	}
	rec = f.Do(t, http.MethodPost, "/auth/set-password", out.AccessToken, `{"password":"`+api.Password+`","documents":[
		{"document":"terms","version":"1.0","accepted":true},{"document":"privacy_policy","version":"1.0","accepted":true}]}`)
	got := acceptances(t, f, api.DecodeTokens(t, rec, http.StatusOK).AccessToken)
	if len(got) != 2 || got["terms 1.0"] != "set_password" || got["privacy_policy 1.0"] != "set_password" {
		t.Errorf("recorded %v", got)
	}
}

// Whoever pre-registered an address they don't own ticked the boxes, not the
// owner the provider proves later.
func TestProvenOwnerAcceptsForThemselves(t *testing.T) {
	f := api.New(t)
	f.RequireLegal()
	project := &f.App.ID
	publishLegal(t, f, project, models.LegalTerms, 1, 0)
	tick := `[{"document":"terms","version":"1.0","accepted":true}]`
	rec := f.Do(t, http.MethodPost, "/auth/register"+api.ScopeQuery(project), "", api.SignUpBody("victim@example.com", tick))
	if rec.Code != http.StatusCreated {
		t.Fatalf("pre-register: %d %s", rec.Code, rec.Body.String())
	}

	f.Provider.As("victim", "victim@example.com")
	out := api.DecodeTokens(t, f.OauthSignIn(t, project), http.StatusCreated)
	rec = f.Do(t, http.MethodPost, "/auth/set-password", out.AccessToken, `{"password":"`+api.Password+`"}`)
	api.WantProblem(t, rec, http.StatusBadRequest, "legal-acceptance-required")
	rec = f.Do(t, http.MethodPost, "/auth/set-password", out.AccessToken, `{"password":"`+api.Password+`","documents":`+tick+`}`)
	out = api.DecodeTokens(t, rec, http.StatusOK)
	if got := acceptances(t, f, out.AccessToken); got["terms 1.0"] != "set_password" {
		t.Errorf("the owner's acceptance: %v", got)
	}
	victim := f.ActorByEmail(t, "victim@example.com", project)
	if all := f.Database.Count(t, `legal_acceptances WHERE actor_id = $1`, victim.ID); all != 2 {
		t.Errorf("the disowned record must stay on file, got %d records", all)
	}
}

// publishLegalAt publishes version 1.0 of the terms, which takes effect at the given time.
func publishLegalAt(t *testing.T, f *api.API, projectID *uuid.UUID, at time.Time) {
	t.Helper()
	_, err := f.DB.InsertLegalDocument(context.Background(), db.InsertLegalDocumentParams{
		Kind:        models.LegalTerms,
		ProjectID:   projectID,
		Major:       1,
		Change:      models.LegalMajor,
		Summary:     "Changed.",
		Content:     "Text",
		ContentHash: "hash",
		EffectiveAt: at,
	})
	api.Must(t, "publish", err)
}

// Who came in by a social login and refuses the documents can't set a
// password without accepting, but can take their data and leave.
func TestLeavingWithoutAccepting(t *testing.T) {
	f := api.New(t)
	project := &f.App.ID
	publishLegalAt(t, f, project, time.Now().Add(-time.Hour))
	f.RequireLegal()
	f.Provider.As("leaver", "leaver@example.com")
	out := api.DecodeTokens(t, f.OauthSignIn(t, project), http.StatusCreated)

	rec := f.Do(t, http.MethodPost, "/auth/set-password", out.AccessToken, `{"password":"`+api.Password+`"}`)
	api.WantProblem(t, rec, http.StatusBadRequest, "legal-acceptance-required")
	rec = f.Do(t, http.MethodGet, "/me/export", out.AccessToken, "")
	api.WantProblem(t, rec, http.StatusOK, "leaver@example.com")
	rec = f.Do(t, http.MethodPost, "/auth/deactivate", out.AccessToken, `{}`)
	if rec.Code/100 != 2 {
		t.Fatalf("deactivate: %d %s", rec.Code, rec.Body.String())
	}
}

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
