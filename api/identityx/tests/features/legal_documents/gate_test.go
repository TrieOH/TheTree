package legal_documents_test

import (
	"context"
	"net/http"
	"testing"
	"time"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
)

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
