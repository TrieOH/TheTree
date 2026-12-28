package legal_documents_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	spec "IdentityX"
	"IdentityX/gen/db"
	"IdentityX/internal/app"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/testsetup/api"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/openapispec"
	"github.com/golang-jwt/jwt/v5"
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

func claimsOf(t *testing.T, token string) models.AccessSub {
	t.Helper()
	claims := &models.AccessClaims{}
	_, _, err := jwt.NewParser().ParseUnverified(token, claims)
	api.Must(t, "parse token", err)
	return claims.Sub
}

// A token signed before the deadline, while the switch was off, is held by
// the same token once the deadline passes and the switch is on.
func TestLegalGateHoldsOldTokensRealDB(t *testing.T) {
	f := api.New(t)
	project := &f.App.ID
	f.Register(t, "held@example.com", api.Password, project)
	f.Register(t, "clean@example.com", api.Password, project)
	clean := api.DecodeTokens(t, f.Login(t, "clean@example.com", api.Password, project), http.StatusOK)
	if claimsOf(t, clean.AccessToken).LegalAcceptanceDue != nil {
		t.Error("with nothing published, no token carries a deadline")
	}

	deadline := time.Now().Add(3 * time.Second).Truncate(time.Second)
	publishLegalAt(t, f, project, deadline)
	held := api.DecodeTokens(t, f.Login(t, "held@example.com", api.Password, project), http.StatusOK)
	if due := claimsOf(t, held.AccessToken).LegalAcceptanceDue; due == nil || !due.Equal(deadline) {
		t.Fatalf("the claim is %v, want %v", due, deadline)
	}
	read := func(token string) *httptest.ResponseRecorder {
		return f.Do(t, http.MethodGet, "/me/notifications", token, "")
	}
	f.RequireLegal()
	api.WantProblem(t, read(held.AccessToken), http.StatusOK, "unread_count")
	f.LegalDocuments.Required = false
	time.Sleep(time.Until(deadline) + 50*time.Millisecond)
	api.WantProblem(t, read(held.AccessToken), http.StatusOK, "unread_count")
	if f.Introspect(t, held.AccessToken).LegalAcceptanceRequired {
		t.Error("nobody is blocked while the switch is off")
	}
	f.RequireLegal()
	api.WantProblem(t, read(held.AccessToken), http.StatusForbidden, `"documents":["terms"]`)
	if !f.Introspect(t, held.AccessToken).LegalAcceptanceRequired {
		t.Error("introspect must say it's blocked")
	}

	// Refreshing doesn't get around it.
	rec := f.Do(t, http.MethodPost, "/auth/refresh", "", "", "Refresh-Token", held.RefreshToken)
	held = api.DecodeTokens(t, rec, http.StatusOK)
	api.WantProblem(t, read(held.AccessToken), http.StatusForbidden, "legal-acceptance-overdue")

	// Accepting frees the same token at once, and the next one is clean.
	rec = f.Do(t, http.MethodGet, "/me/legal-documents", held.AccessToken, "")
	var status models.MyLegalDocuments
	api.Must(t, "decode", json.Unmarshal(rec.Body.Bytes(), &status))
	if rec.Code != http.StatusOK || !status.Blocked || len(status.Items) != 1 || !status.Items[0].NeedsAcceptance {
		t.Fatalf("status: %d %s", rec.Code, rec.Body.String())
	}
	rec = f.Do(t, http.MethodPost, "/projects/"+project.String()+"/legal-documents/terms/acceptances", held.AccessToken, `{"version":"1.0"}`)
	api.WantProblem(t, rec, http.StatusOK, `"version":"1.0"`)
	api.WantProblem(t, read(held.AccessToken), http.StatusOK, "unread_count")
	again := api.DecodeTokens(t, f.Login(t, "held@example.com", api.Password, project), http.StatusOK)
	if due := claimsOf(t, again.AccessToken).LegalAcceptanceDue; due != nil {
		t.Errorf("still due: %v", due)
	}
}

var pathParam = regexp.MustCompile(`\{[^}]+\}`)

// A blocked person is refused on every route a session can call, but for
// the ones that let them read, accept, take their data and leave.
func TestLegalGateRoutesRealDB(t *testing.T) {
	f := api.New(t)
	f.Register(t, "blocked@example.com", api.Password, nil)
	publishLegalAt(t, f, nil, time.Now().Add(-time.Hour))
	f.RequireLegal()
	signIn := func() string {
		return api.DecodeTokens(t, f.Login(t, "blocked@example.com", api.Password, nil), http.StatusOK).AccessToken
	}
	token := signIn()

	ops, err := openapispec.Operations(spec.OpenAPISpec)
	api.Must(t, "spec", err)
	open := slices.Concat(legal_documents.OpenPastDeadline, app.OptionalAuth)
	gated := 0
	for _, op := range ops {
		if !slices.Contains(op.Schemes, "bearerAuth") || slices.Contains(open, op.OperationID) {
			continue
		}
		path := pathParam.ReplaceAllStringFunc(op.Path, func(p string) string {
			switch p {
			case "{kind}":
				return "terms"
			case "{version}":
				return "1.0"
			case "{provider}":
				return "google"
			}
			return uuid.New().String()
		})
		body := ""
		if op.Method != http.MethodGet {
			body = "{}" // a body is decoded before the gate runs
		}
		rec := f.Do(t, op.Method, path, token, body)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "legal-acceptance-overdue") {
			t.Errorf("%s %s (%s) isn't held: %d %s", op.Method, op.Path, op.OperationID, rec.Code, rec.Body.String())
		}
		gated++
	}
	if gated < 40 {
		t.Errorf("only %d routes were tried", gated)
	}

	for _, c := range []struct{ method, path, body string }{
		{http.MethodGet, "/legal-documents/terms", ""},
		{http.MethodGet, "/legal-documents/terms/versions", ""},
		{http.MethodGet, "/me/legal-documents", ""},
		{http.MethodGet, "/auth/introspect", ""},
		{http.MethodGet, "/me/export", ""},
	} {
		rec := f.Do(t, c.method, c.path, token, c.body)
		if rec.Code != http.StatusOK {
			t.Errorf("%s %s: %d %s", c.method, c.path, rec.Code, rec.Body.String())
		}
	}
	for _, path := range []string{"/auth/logout", "/auth/logout-all"} {
		rec := f.Do(t, http.MethodPost, path, token, "")
		if rec.Code/100 != 2 {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second))) // logout-all covers its whole second
		token = signIn()
	}
	rec := f.Do(t, http.MethodPost, "/auth/deactivate", token, `{}`)
	if rec.Code/100 != 2 {
		t.Errorf("deactivate: %d %s", rec.Code, rec.Body.String())
	}
}

// Who came in by a social login and refuses the documents can't set a
// password without accepting, but can take their data and leave.
func TestLeavingWithoutAcceptingRealDB(t *testing.T) {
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

// Publishing, the stats and the CSV over HTTP, with a real session.
func TestLegalPublishingRoutesRealDB(t *testing.T) {
	f := api.New(t)
	project := &f.App.ID
	f.Register(t, "boss@example.com", api.Password, nil)
	f.Register(t, "reader@example.com", api.Password, project)
	boss := f.ActorByEmail(t, "boss@example.com", nil)
	_, err := f.Pool.Exec(context.Background(), `UPDATE projects SET organization_id = NULL, owner_id = $1 WHERE id = $2`, boss.ID, project)
	api.Must(t, "take the project", err)
	api.Must(t, "role", f.DB.AddProjectMember(context.Background(), db.AddProjectMemberParams{
		ProjectID: *project,
		ActorID:   boss.ID,
		Role:      models.ProjectRoleOwner,
		Metadata:  json.RawMessage(`{}`),
	}))
	token := api.DecodeTokens(t, f.Login(t, "boss@example.com", api.Password, nil), http.StatusOK).AccessToken
	base := "/projects/" + project.String() + "/legal-documents/terms"

	rec := f.Do(t, http.MethodPost, base+"/versions", token, `{"change":"major","summary":"New.","content":"Text"}`)
	api.WantProblem(t, rec, http.StatusConflict, `"affected_users":1`)
	rec = f.Do(t, http.MethodPost, base+"/versions", token, `{"change":"major","summary":"New.","content":"Text","affected_users":1,"effective_at":"2020-01-01T00:00:00Z"}`)
	api.WantProblem(t, rec, http.StatusBadRequest, "at least 30 days")
	rec = f.Do(t, http.MethodPost, base+"/versions", token, `{"change":"major","summary":"New.","content":"Text","affected_users":1}`)
	api.WantProblem(t, rec, http.StatusOK, `"withdrawn_at":null`)

	reader := api.DecodeTokens(t, f.Login(t, "reader@example.com", api.Password, project), http.StatusOK).AccessToken
	api.WantProblem(t, f.Do(t, http.MethodGet, "/me/notifications", reader, ""), http.StatusOK, models.NotificationLegalPublished)
	api.WantProblem(t, f.Do(t, http.MethodPost, base+"/acceptances", reader, `{"version":"1.0"}`), http.StatusOK, `"version":"1.0"`)
	api.WantProblem(t, f.Do(t, http.MethodGet, base+"/stats", token, ""), http.StatusOK, `"accepted":1`)
	rec = f.Do(t, http.MethodGet, base+"/acceptances.csv", token, "")
	api.WantProblem(t, rec, http.StatusOK, "reader@example.com,terms,1.0")
	if got := rec.Header().Get("Content-Type"); got != "text/csv" {
		t.Errorf("content type %q", got)
	}
	api.WantProblem(t, f.Do(t, http.MethodGet, base+"/acceptances.csv", reader, ""), http.StatusForbidden, "insufficient-role")

	rec = f.Do(t, http.MethodPut, base+"/draft", token, `{"change":"major","content":"Next"}`)
	api.WantProblem(t, rec, http.StatusOK, `"publish_on":null`)
	api.WantProblem(t, f.Do(t, http.MethodGet, base+"/draft", reader, ""), http.StatusForbidden, "insufficient-role")
	rec = f.Do(t, http.MethodPost, base+"/draft:test-email", token, "")
	if rec.Code != http.StatusNoContent {
		t.Errorf("test email: %d %s", rec.Code, rec.Body.String())
	}
	rec = f.Do(t, http.MethodDelete, base+"/draft", token, "")
	if rec.Code != http.StatusNoContent {
		t.Errorf("delete draft: %d %s", rec.Code, rec.Body.String())
	}
	api.WantProblem(t, f.Do(t, http.MethodPost, base+"/versions/1.0:withdraw", token, ""), http.StatusOK, `"withdrawn_at":"`)
	api.WantProblem(t, f.Do(t, http.MethodPost, base+"/versions/1.0:withdraw", token, ""), http.StatusConflict, "legal-document-withdrawn")
}
