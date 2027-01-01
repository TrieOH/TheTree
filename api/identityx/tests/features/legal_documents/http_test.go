package legal_documents_test

import (
	"context"
	"net/http"
	"testing"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/internal/features/legal_documents"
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

func acceptances(t *testing.T, f *api.API, actorID uuid.UUID) map[string]string {
	t.Helper()
	rows, err := f.Pool.Query(context.Background(), `
		SELECT ld.kind || ' ' || ld.major || '.' || ld.revision, la.source
		FROM legal_acceptances la JOIN legal_documents ld ON ld.id = la.document_id
		WHERE la.actor_id = $1 AND la.disowned_at IS NULL`, actorID)
	api.Must(t, "acceptances", err)
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var version, source string
		api.Must(t, "scan", rows.Scan(&version, &source))
		out[version] = source
	}
	api.Must(t, "rows", rows.Err())
	return out
}

// Boot publishes nothing while documents are drafts, so nobody is asked for
// anything, even with the switch on.
func TestBootWithDraftDocuments(t *testing.T) {
	f := api.New(t)
	f.RequireLegal()
	drafts, err := legal_documents.EmbeddedDocuments()
	api.Must(t, "embedded", err)
	for i := range drafts {
		drafts[i].Draft = true
	}
	api.Must(t, "startup sync", f.LegalDocuments.SyncPlatformDocumentsWith(context.Background(), drafts))
	rec := f.Do(t, http.MethodGet, "/legal-documents/terms", "", "")
	api.WantProblem(t, rec, http.StatusNotFound, "not-found")
	f.Register(t, "drafts@example.com", api.Password, nil)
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
	actor := f.ActorByEmail(t, "social@example.com", project)
	if got := acceptances(t, f, actor.ID); len(got) != 0 {
		t.Fatalf("a social login accepted %v", got)
	}

	rec := f.Do(t, http.MethodPost, "/auth/set-password", out.AccessToken, `{"password":"`+api.Password+`"}`)
	api.WantProblem(t, rec, http.StatusBadRequest, "legal-acceptance-required")
	if f.ActorByEmail(t, "social@example.com", project).PasswordHash != nil {
		t.Fatal("a refused set-password set the password")
	}
	rec = f.Do(t, http.MethodPost, "/auth/set-password", out.AccessToken, `{"password":"`+api.Password+`","documents":[
		{"document":"terms","version":"1.0","accepted":true},{"document":"privacy_policy","version":"1.0","accepted":true}]}`)
	api.DecodeTokens(t, rec, http.StatusOK)
	got := acceptances(t, f, actor.ID)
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
	api.DecodeTokens(t, rec, http.StatusOK)

	actor := f.ActorByEmail(t, "victim@example.com", project)
	if got := acceptances(t, f, actor.ID); got["terms 1.0"] != "set_password" {
		t.Errorf("the owner's acceptance: %v", got)
	}
	var all int
	api.Must(t, "count", f.Pool.QueryRow(context.Background(), `SELECT count(*) FROM legal_acceptances WHERE actor_id = $1`, actor.ID).Scan(&all))
	if all != 2 {
		t.Errorf("the disowned record must stay on file, got %d records", all)
	}
}
