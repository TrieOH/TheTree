package app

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
	"IdentityX/errs"
	"IdentityX/internal/app/errmap"
	"IdentityX/internal/config"
	"IdentityX/internal/problems"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/openapispec"
	"github.com/golang-jwt/jwt/v5"
)

func TestLegalGateDecisions(t *testing.T) {
	httpserver.UseProblems(problems.Mapper(errmap.Problem), "http://identityx.test")
	human := models.Subject{ID: uuid.New(), Type: models.HumanActorType}
	token := models.Credential{Type: models.TokenCredentialType}
	past, future := new(time.Now().Add(-time.Second)), new(time.Now().Add(time.Hour))

	for name, c := range map[string]struct {
		ident     *models.Identity
		overdue   bool
		wantCheck bool
	}{
		"public route, no caller": {nil, true, false},
		"nothing to accept":       {&models.Identity{Sub: human, Cred: token}, true, false},
		"before the deadline":     {&models.Identity{Sub: human, Cred: token, LegalAcceptanceDue: future}, true, false},
		"past it":                 {&models.Identity{Sub: human, Cred: token, LegalAcceptanceDue: past}, true, true},
		"past it, accepted since": {&models.Identity{Sub: human, Cred: token, LegalAcceptanceDue: past}, false, true},
		"service":                 {&models.Identity{Sub: models.Subject{Type: models.ServiceActorType}, Cred: token, LegalAcceptanceDue: past}, true, false},
		"api key":                 {&models.Identity{Sub: human, Cred: models.Credential{Type: models.APIKeyCredentialType}, LegalAcceptanceDue: past}, true, false},
	} {
		t.Run(name, func(t *testing.T) {
			checked, reached := false, false
			gate := legalAcceptanceGate(func(context.Context, uuid.UUID) error {
				checked = true
				if c.overdue {
					return &errs.LegalAcceptanceOverdueError{Documents: []string{"terms"}}
				}
				return nil
			})
			req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/x", nil)
			if c.ident != nil {
				req = req.WithContext(models.WithIdentity(req.Context(), c.ident))
			}
			rec := httptest.NewRecorder()
			gate(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true })).ServeHTTP(rec, req)
			if checked != c.wantCheck {
				t.Errorf("read the account = %v, want %v (only a token past its deadline does)", checked, c.wantCheck)
			}
			if blocked := c.wantCheck && c.overdue; reached == blocked {
				t.Errorf("reached the route = %v: %d %s", reached, rec.Code, rec.Body.String())
			} else if blocked {
				wantProblem(t, rec, http.StatusForbidden, "legal-acceptance-overdue")
			}
		})
	}
}

// publishLegalAt publishes a major that takes effect at the given time.
func (f *unifiedFixture) publishLegalAt(t *testing.T, projectID *uuid.UUID, major int, at time.Time) {
	t.Helper()
	_, err := f.DB.InsertLegalDocument(context.Background(), sqlc.InsertLegalDocumentParams{
		Kind:        models.LegalTerms,
		ProjectID:   projectID,
		Major:       major,
		Change:      models.LegalMajor,
		Summary:     "Changed.",
		Content:     "Text",
		ContentHash: "hash",
		EffectiveAt: at,
	})
	mustNoErrApp(t, "publish", err)
}

func claimsOf(t *testing.T, token string) models.AccessSub {
	t.Helper()
	claims := &models.AccessClaims{}
	_, _, err := jwt.NewParser().ParseUnverified(token, claims)
	mustNoErrApp(t, "parse token", err)
	return claims.Sub
}

// A token signed before the deadline, while the switch was off, is held by
// the same token once the deadline passes and the switch is on.
func TestLegalGateHoldsOldTokensRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	project := &f.project.ID
	f.register(t, "held@example.com", legalTestPassword, project)
	f.register(t, "clean@example.com", legalTestPassword, project)
	clean := decodeTokens(t, f.login(t, "clean@example.com", legalTestPassword, project), http.StatusOK)
	if claimsOf(t, clean.AccessToken).LegalAcceptanceDue != nil {
		t.Error("with nothing published, no token carries a deadline")
	}

	deadline := time.Now().Add(3 * time.Second).Truncate(time.Second)
	f.publishLegalAt(t, project, 1, deadline)
	held := decodeTokens(t, f.login(t, "held@example.com", legalTestPassword, project), http.StatusOK)
	if due := claimsOf(t, held.AccessToken).LegalAcceptanceDue; due == nil || !due.Equal(deadline) {
		t.Fatalf("the claim is %v, want %v", due, deadline)
	}
	read := func(token string) *httptest.ResponseRecorder {
		return f.do(t, http.MethodGet, "/me/notifications", token, "")
	}
	f.requireLegal()
	wantProblem(t, read(held.AccessToken), http.StatusOK, "unread_count")
	f.legalOps.Required = false
	time.Sleep(time.Until(deadline) + 50*time.Millisecond)
	wantProblem(t, read(held.AccessToken), http.StatusOK, "unread_count")
	if f.introspect(t, held.AccessToken).LegalAcceptanceRequired {
		t.Error("nobody is blocked while the switch is off")
	}
	f.requireLegal()
	wantProblem(t, read(held.AccessToken), http.StatusForbidden, `"documents":["terms"]`)
	if !f.introspect(t, held.AccessToken).LegalAcceptanceRequired {
		t.Error("introspect must say it's blocked")
	}

	// Refreshing doesn't get around it.
	rec := f.do(t, http.MethodPost, "/auth/refresh", "", "", "Refresh-Token", held.RefreshToken)
	held = decodeTokens(t, rec, http.StatusOK)
	wantProblem(t, read(held.AccessToken), http.StatusForbidden, "legal-acceptance-overdue")

	// Accepting frees the same token at once, and the next one is clean.
	rec = f.do(t, http.MethodGet, "/me/legal-documents", held.AccessToken, "")
	var status models.MyLegalDocuments
	mustNoErrApp(t, "decode", json.Unmarshal(rec.Body.Bytes(), &status))
	if rec.Code != http.StatusOK || !status.Blocked || len(status.Items) != 1 || !status.Items[0].NeedsAcceptance {
		t.Fatalf("status: %d %s", rec.Code, rec.Body.String())
	}
	rec = f.do(t, http.MethodPost, "/projects/"+project.String()+"/legal-documents/terms/acceptances", held.AccessToken, `{"version":"1.0"}`)
	wantProblem(t, rec, http.StatusOK, `"version":"1.0"`)
	wantProblem(t, read(held.AccessToken), http.StatusOK, "unread_count")
	again := decodeTokens(t, f.login(t, "held@example.com", legalTestPassword, project), http.StatusOK)
	if due := claimsOf(t, again.AccessToken).LegalAcceptanceDue; due != nil {
		t.Errorf("still due: %v", due)
	}
}

var pathParam = regexp.MustCompile(`\{[^}]+\}`)

// A blocked person is refused on every route a session can call, but for
// the ones that let them read, accept, take their data and leave.
func TestLegalGateRoutesRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	f.register(t, "blocked@example.com", legalTestPassword, nil)
	f.publishLegalAt(t, nil, 1, time.Now().Add(-time.Hour))
	f.requireLegal()
	signIn := func() string {
		return decodeTokens(t, f.login(t, "blocked@example.com", legalTestPassword, nil), http.StatusOK).AccessToken
	}
	token := signIn()

	ops, err := openapispec.Operations(spec.OpenAPISpec)
	mustNoErrApp(t, "spec", err)
	var open []string
	for _, g := range guards(completedSetup(), f.DB, f.legalOps.CheckAccess, httpserver.Authenticators{}) {
		if g.Name == "legal gate" || g.Name == "optional auth" {
			open = append(append(open, g.Except...), g.Only...)
		}
	}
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
		rec := f.do(t, op.Method, path, token, body)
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
		rec := f.do(t, c.method, c.path, token, c.body)
		if rec.Code != http.StatusOK {
			t.Errorf("%s %s: %d %s", c.method, c.path, rec.Code, rec.Body.String())
		}
	}
	for _, path := range []string{"/auth/logout", "/auth/logout-all"} {
		rec := f.do(t, http.MethodPost, path, token, "")
		if rec.Code/100 != 2 {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second))) // logout-all covers its whole second
		token = signIn()
	}
	rec := f.do(t, http.MethodPost, "/auth/deactivate", token, `{}`)
	if rec.Code/100 != 2 {
		t.Errorf("deactivate: %d %s", rec.Code, rec.Body.String())
	}
}

// Who came in by a social login and refuses the documents can't set a
// password without accepting, but can take their data and leave.
func TestLeavingWithoutAcceptingRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	project := &f.project.ID
	f.publishLegalAt(t, project, 1, time.Now().Add(-time.Hour))
	f.requireLegal()
	f.provider.as("leaver", "leaver@example.com")
	out := decodeTokens(t, f.oauthSignIn(t, project), http.StatusCreated)

	rec := f.do(t, http.MethodPost, "/auth/set-password", out.AccessToken, `{"password":"`+legalTestPassword+`"}`)
	wantProblem(t, rec, http.StatusBadRequest, "legal-acceptance-required")
	rec = f.do(t, http.MethodGet, "/me/export", out.AccessToken, "")
	wantProblem(t, rec, http.StatusOK, "leaver@example.com")
	rec = f.do(t, http.MethodPost, "/auth/deactivate", out.AccessToken, `{}`)
	if rec.Code/100 != 2 {
		t.Fatalf("deactivate: %d %s", rec.Code, rec.Body.String())
	}
}

// Publishing, the stats and the CSV over HTTP, with a real session.
func TestLegalPublishingRoutesRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	project := &f.project.ID
	f.register(t, "boss@example.com", legalTestPassword, nil)
	f.register(t, "reader@example.com", legalTestPassword, project)
	boss := f.actorByEmail(t, "boss@example.com", nil)
	_, err := f.Pool.Exec(context.Background(), `UPDATE projects SET organization_id = NULL, owner_id = $1 WHERE id = $2`, boss.ID, project)
	mustNoErrApp(t, "take the project", err)
	mustNoErrApp(t, "role", f.DB.AddProjectMember(context.Background(), sqlc.AddProjectMemberParams{
		ProjectID: *project,
		ActorID:   boss.ID,
		Role:      models.ProjectRoleOwner,
		Metadata:  json.RawMessage(`{}`),
	}))
	token := decodeTokens(t, f.login(t, "boss@example.com", legalTestPassword, nil), http.StatusOK).AccessToken
	base := "/projects/" + project.String() + "/legal-documents/terms"

	rec := f.do(t, http.MethodPost, base+"/versions", token, `{"change":"major","summary":"New.","content":"Text"}`)
	wantProblem(t, rec, http.StatusConflict, `"affected_users":1`)
	rec = f.do(t, http.MethodPost, base+"/versions", token, `{"change":"major","summary":"New.","content":"Text","affected_users":1,"effective_at":"2020-01-01T00:00:00Z"}`)
	wantProblem(t, rec, http.StatusBadRequest, "at least 30 days")
	rec = f.do(t, http.MethodPost, base+"/versions", token, `{"change":"major","summary":"New.","content":"Text","affected_users":1}`)
	wantProblem(t, rec, http.StatusOK, `"withdrawn_at":null`)

	reader := decodeTokens(t, f.login(t, "reader@example.com", legalTestPassword, project), http.StatusOK).AccessToken
	wantProblem(t, f.do(t, http.MethodGet, "/me/notifications", reader, ""), http.StatusOK, models.NotificationLegalPublished)
	wantProblem(t, f.do(t, http.MethodPost, base+"/acceptances", reader, `{"version":"1.0"}`), http.StatusOK, `"version":"1.0"`)
	wantProblem(t, f.do(t, http.MethodGet, base+"/stats", token, ""), http.StatusOK, `"accepted":1`)
	rec = f.do(t, http.MethodGet, base+"/acceptances.csv", token, "")
	wantProblem(t, rec, http.StatusOK, "reader@example.com,terms,1.0")
	if got := rec.Header().Get("Content-Type"); got != "text/csv" {
		t.Errorf("content type %q", got)
	}
	wantProblem(t, f.do(t, http.MethodGet, base+"/acceptances.csv", reader, ""), http.StatusForbidden, "insufficient-role")

	rec = f.do(t, http.MethodPut, base+"/draft", token, `{"change":"major","content":"Next"}`)
	wantProblem(t, rec, http.StatusOK, `"publish_on":null`)
	wantProblem(t, f.do(t, http.MethodGet, base+"/draft", reader, ""), http.StatusForbidden, "insufficient-role")
	rec = f.do(t, http.MethodPost, base+"/draft:test-email", token, "")
	if rec.Code != http.StatusNoContent {
		t.Errorf("test email: %d %s", rec.Code, rec.Body.String())
	}
	rec = f.do(t, http.MethodDelete, base+"/draft", token, "")
	if rec.Code != http.StatusNoContent {
		t.Errorf("delete draft: %d %s", rec.Code, rec.Body.String())
	}
	wantProblem(t, f.do(t, http.MethodPost, base+"/versions/1.0:withdraw", token, ""), http.StatusOK, `"withdrawn_at":"`)
	wantProblem(t, f.do(t, http.MethodPost, base+"/versions/1.0:withdraw", token, ""), http.StatusConflict, "legal-document-withdrawn")
}

func TestLifetimesAreChecked(t *testing.T) {
	ok := config.Config{KeyLifetime: 168 * time.Hour, RotateKeysJobDuration: 24 * time.Hour, AccessTokenLifetime: time.Hour}
	mustNoErrApp(t, "production's", checkLifetimes(ok))
	long := ok
	long.AccessTokenLifetime = 30 * 24 * time.Hour
	if checkLifetimes(long) == nil {
		t.Error("an access token that outlives a notice would pass the legal gate")
	}
}
