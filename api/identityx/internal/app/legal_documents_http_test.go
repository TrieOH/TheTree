package app

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"uuid"

	"IdentityX/internal/authz"
	"IdentityX/internal/features/profiles"
	"IdentityX/models"
)

const legalTestPassword = "S3curePassw0rd!"

// publishLegal publishes a version straight through the repo. A nil project
// is the platform.
func (f *unifiedFixture) publishLegal(t *testing.T, projectID *uuid.UUID, kind models.LegalDocumentKind, major, revision int) {
	t.Helper()
	_, err := f.r.Legal.Publish(context.Background(), models.LegalDocument{
		ProjectID: projectID, Kind: kind, Version: models.LegalVersion{Major: major, Revision: revision},
		Change: models.LegalMajor, Summary: "Changed.", Content: "Text", ContentHash: "hash",
	})
	mustNoErrApp(t, "publish", err)
}

func (f *unifiedFixture) acceptances(t *testing.T, actorID uuid.UUID) map[string]string {
	t.Helper()
	rows, err := f.pool.Query(context.Background(), `
		SELECT ld.kind || ' ' || ld.major || '.' || ld.revision, la.source
		FROM legal_acceptances la JOIN legal_documents ld ON ld.id = la.document_id
		WHERE la.actor_id = $1 AND la.disowned_at IS NULL`, actorID)
	mustNoErrApp(t, "acceptances", err)
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var version, source string
		mustNoErrApp(t, "scan", rows.Scan(&version, &source))
		out[version] = source
	}
	mustNoErrApp(t, "rows", rows.Err())
	return out
}

// requireLegal turns the enforcement switch on.
func (f *unifiedFixture) requireLegal() { f.legalOps.Required = true }

func signUpBody(email, documents string) string {
	return `{"email":"` + email + `","password":"` + legalTestPassword + `","documents":` + documents + `}`
}

// Boot publishes nothing while both embedded documents are drafts, so nobody
// is asked for anything, even with the switch on.
func TestBootWithDraftDocumentsRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	f.requireLegal()
	profilesOps := profiles.New(profiles.Deps{
		Profiles: f.r.Profiles, Schemas: f.r.ProfileSchemas, Actors: f.r.Actors,
		Authz: authz.New(f.r.Organizations, f.r.Projects, f.r.PlatformRoles),
	})
	mustNoErrApp(t, "startup sync", syncEmbeddedDefaults(context.Background(), operations{profiles: profilesOps, legalDocuments: f.legalOps}))
	rec := f.do(t, http.MethodGet, "/legal-documents/terms", "", "")
	wantProblem(t, rec, http.StatusNotFound, "not-found")
	f.register(t, "drafts@example.com", legalTestPassword, nil)
}

func TestSignUpTicksRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	project := &f.project.ID
	f.publishLegal(t, project, models.LegalTerms, 1, 0)
	f.publishLegal(t, project, models.LegalTerms, 2, 0)
	f.publishLegal(t, project, models.LegalTerms, 2, 1)
	f.publishLegal(t, project, models.LegalPrivacyPolicy, 1, 0)
	path := "/auth/register" + scopeQuery(project)
	signUp := func(email, documents string) int {
		t.Helper()
		return f.do(t, http.MethodPost, path, "", signUpBody(email, documents)).Code
	}

	// Switch off: a missing tick is let through, a sent one is checked.
	f.register(t, "off-none@example.com", legalTestPassword, project)
	if got := signUp("off-one@example.com", `[{"document":"terms","version":"2.0","accepted":true}]`); got != http.StatusCreated {
		t.Fatalf("a stale revision: %d", got)
	}
	got := f.acceptances(t, f.actorByEmail(t, "off-one@example.com", project).ID)
	if len(got) != 1 || got["terms 2.0"] != "sign_up" {
		t.Errorf("recorded %v, want terms 2.0 as shown", got)
	}
	rec := f.do(t, http.MethodPost, path, "", signUpBody("off-stale@example.com", `[{"document":"terms","version":"1.0","accepted":true}]`))
	wantProblem(t, rec, http.StatusConflict, "legal-version-outdated")
	wantProblem(t, rec, http.StatusConflict, `"current_version":"2.1"`)

	// Switch on: both are needed, each ticked.
	f.requireLegal()
	rec = f.do(t, http.MethodPost, path, "", signUpBody("on-none@example.com", `[]`))
	wantProblem(t, rec, http.StatusBadRequest, "legal-acceptance-required")
	wantProblem(t, rec, http.StatusBadRequest, `"documents":["terms","privacy_policy"]`)
	rec = f.do(t, http.MethodPost, path, "", signUpBody("on-unticked@example.com",
		`[{"document":"terms","version":"2.1","accepted":true},{"document":"privacy_policy","version":"1.0","accepted":false}]`))
	wantProblem(t, rec, http.StatusBadRequest, `"documents":["privacy_policy"]`)
	_, err := f.r.Actors.GetByEmail(context.Background(), "on-unticked@example.com", project)
	if err == nil {
		t.Error("a refused sign-up left an account")
	}
	both := `[{"document":"terms","version":"2.1","accepted":true},{"document":"privacy_policy","version":"1.0","accepted":true}]`
	if got := signUp("on-both@example.com", both); got != http.StatusCreated {
		t.Fatalf("both ticked: %d", got)
	}
	if got := f.acceptances(t, f.actorByEmail(t, "on-both@example.com", project).ID); len(got) != 2 {
		t.Errorf("recorded %v", got)
	}

	// The platform has nothing published, and a project's documents aren't its.
	f.register(t, "platform@example.com", legalTestPassword, nil)

	// Someone who signed up before the switch still signs in, and accepts.
	out := decodeTokens(t, f.login(t, "off-none@example.com", legalTestPassword, project), http.StatusOK)
	accept := "/projects/" + project.String() + "/legal-documents/privacy_policy/acceptances"
	rec = f.do(t, http.MethodPost, accept, out.AccessToken, `{"version":"1.0"}`)
	var acceptance models.LegalAcceptance
	mustNoErrApp(t, "decode acceptance", json.Unmarshal(rec.Body.Bytes(), &acceptance))
	if rec.Code != http.StatusOK || acceptance.Source != models.LegalAcceptedSignedIn || acceptance.Version.String() != "1.0" {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body.String())
	}
	rec = f.do(t, http.MethodPost, accept, "", `{"version":"1.0"}`)
	wantProblem(t, rec, http.StatusUnauthorized, "unauthenticated")

	// Anyone reads the versions.
	rec = f.do(t, http.MethodGet, "/projects/"+project.String()+"/legal-documents/terms/versions", "", "")
	wantProblem(t, rec, http.StatusOK, `"version":"1.0"`)
	rec = f.do(t, http.MethodGet, "/projects/"+project.String()+"/legal-documents/terms/versions/1.0", "", "")
	wantProblem(t, rec, http.StatusOK, `"content":"Text"`)
	rec = f.do(t, http.MethodGet, "/projects/"+project.String()+"/legal-documents/cookies", "", "")
	wantProblem(t, rec, http.StatusBadRequest, "validation")
}

// A social login asks for nothing; the new account accepts with its first
// password.
func TestOAuthAccountAcceptsAtSetPasswordRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	f.requireLegal()
	project := &f.project.ID
	f.publishLegal(t, project, models.LegalTerms, 1, 0)
	f.publishLegal(t, project, models.LegalPrivacyPolicy, 1, 0)

	f.provider.as("legal-1", "social@example.com")
	out := decodeTokens(t, f.oauthSignIn(t, project), http.StatusCreated)
	actor := f.actorByEmail(t, "social@example.com", project)
	if got := f.acceptances(t, actor.ID); len(got) != 0 {
		t.Fatalf("a social login accepted %v", got)
	}

	rec := f.do(t, http.MethodPost, "/auth/set-password", out.AccessToken, `{"password":"`+legalTestPassword+`"}`)
	wantProblem(t, rec, http.StatusBadRequest, "legal-acceptance-required")
	if f.actorByEmail(t, "social@example.com", project).PasswordHash != nil {
		t.Fatal("a refused set-password set the password")
	}
	rec = f.do(t, http.MethodPost, "/auth/set-password", out.AccessToken, `{"password":"`+legalTestPassword+`","documents":[
		{"document":"terms","version":"1.0","accepted":true},{"document":"privacy_policy","version":"1.0","accepted":true}]}`)
	decodeTokens(t, rec, http.StatusOK)
	got := f.acceptances(t, actor.ID)
	if len(got) != 2 || got["terms 1.0"] != "set_password" || got["privacy_policy 1.0"] != "set_password" {
		t.Errorf("recorded %v", got)
	}
}

// Whoever pre-registered an address they don't own ticked the boxes, not the
// owner the provider proves later.
func TestProvenOwnerAcceptsForThemselvesRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	f.requireLegal()
	project := &f.project.ID
	f.publishLegal(t, project, models.LegalTerms, 1, 0)
	tick := `[{"document":"terms","version":"1.0","accepted":true}]`
	rec := f.do(t, http.MethodPost, "/auth/register"+scopeQuery(project), "", signUpBody("victim@example.com", tick))
	if rec.Code != http.StatusCreated {
		t.Fatalf("pre-register: %d %s", rec.Code, rec.Body.String())
	}

	f.provider.as("victim", "victim@example.com")
	out := decodeTokens(t, f.oauthSignIn(t, project), http.StatusCreated)
	rec = f.do(t, http.MethodPost, "/auth/set-password", out.AccessToken, `{"password":"`+legalTestPassword+`"}`)
	wantProblem(t, rec, http.StatusBadRequest, "legal-acceptance-required")
	rec = f.do(t, http.MethodPost, "/auth/set-password", out.AccessToken, `{"password":"`+legalTestPassword+`","documents":`+tick+`}`)
	decodeTokens(t, rec, http.StatusOK)

	actor := f.actorByEmail(t, "victim@example.com", project)
	if got := f.acceptances(t, actor.ID); got["terms 1.0"] != "set_password" {
		t.Errorf("the owner's acceptance: %v", got)
	}
	var all int
	mustNoErrApp(t, "count", f.pool.QueryRow(context.Background(), `SELECT count(*) FROM legal_acceptances WHERE actor_id = $1`, actor.ID).Scan(&all))
	if all != 2 {
		t.Errorf("the disowned record must stay on file, got %d records", all)
	}
}
