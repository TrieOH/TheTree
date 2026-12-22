package app

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/internal/cachetags"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/telemetry"
)

// The made-up ids that the documentation of CPF and CNPJ uses.
const (
	exampleCPF  = "111.444.777-35"
	exampleCNPJ = "12.ABC.345/01DE-35"
)

// publishAgreement publishes a major of the agreement that takes effect at
// the given time.
func (f *unifiedFixture) publishAgreement(t *testing.T, major int, at time.Time) *models.LegalDocument {
	t.Helper()
	doc, err := f.r.Legal.Publish(context.Background(), models.LegalDocument{
		Kind: models.LegalProjectAgreement, Version: models.LegalVersion{Major: major}, Change: models.LegalMajor,
		Summary: "Changed.", Content: "Text", ContentHash: "hash", EffectiveAt: at,
	})
	mustNoErrApp(t, "publish agreement", err)
	return doc
}

// signUp makes a platform account and returns it with a session.
func (f *unifiedFixture) signUp(t *testing.T, email string) (*models.Actor, string) {
	t.Helper()
	f.register(t, email, legalTestPassword, nil)
	return f.actorByEmail(t, email, nil), decodeTokens(t, f.login(t, email, legalTestPassword, nil), http.StatusOK).AccessToken
}

func (f *unifiedFixture) createProject(t *testing.T, token, slug, more string) *httptest.ResponseRecorder {
	t.Helper()
	return f.do(t, http.MethodPost, "/projects", token, `{"name":"Acme","brand_slug":"`+slug+`"`+more+`}`)
}

func decodeAs[T any](t *testing.T, rec *httptest.ResponseRecorder, status int) T {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("want %d, got %d: %s", status, rec.Code, rec.Body.String())
	}
	var out T
	mustNoErrApp(t, "decode", json.Unmarshal(rec.Body.Bytes(), &out))
	return out
}

func (f *unifiedFixture) scalar(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var out string
	mustNoErrApp(t, sql, f.pool.QueryRow(t.Context(), sql, args...).Scan(&out))
	return out
}

func (f *unifiedFixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	_, err := f.pool.Exec(t.Context(), sql, args...)
	mustNoErrApp(t, sql, err)
}

// giveProject makes the actor the owner of the fixture's project, which has
// users and a social login.
func (f *unifiedFixture) giveProject(t *testing.T, owner *models.Actor) {
	t.Helper()
	f.exec(t, `UPDATE projects SET organization_id = NULL, owner_id = $1 WHERE id = $2`, owner.ID, f.project.ID)
	f.exec(t, `INSERT INTO project_members (project_id, actor_id, role) VALUES ($1, $2, 'owner')`, f.project.ID, owner.ID)
}

// With the switch off, what today's fronts send still creates a project, and
// what they don't send yet is checked and kept when it comes.
func TestCreateProjectSwitchOffRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	owner, token := f.signUp(t, "maker@example.com")
	wantProblem(t, f.createProject(t, token, "nothingnew", ""), http.StatusCreated, `"description":""`)

	doc := f.publishAgreement(t, 1, time.Now().Add(30*24*time.Hour))
	bare := decodeAs[models.Project](t, f.createProject(t, token, "stillfine", ""), http.StatusCreated)
	kind := models.NotificationLegalPublished
	told, err := f.r.Notifications.ListForActor(t.Context(), owner.ID, false, &kind, 10, 0)
	mustNoErrApp(t, "notifications", err)
	if len(told) != 1 || *told[0].ReferenceID != doc.ID {
		t.Errorf("an owner who missed the announcement has to hear of the agreement: %+v", told)
	}

	for name, c := range map[string]struct{ more, want string }{
		"tax id with wrong digits": {`,"legal_name":"Ana","tax_id":"111.444.777-36"`, "must be a valid CPF or CNPJ"},
		"tax id without a name":    {`,"tax_id":"` + exampleCPF + `"`, "go together"},
		"name without a tax id":    {`,"legal_name":"Ana"`, "go together"},
		"support email isn't one":  {`,"support_email":"Help <help@example.com>"`, "support_email"},
		"long description":         {`,"description":"` + strings.Repeat("é", 501) + `"`, "500"},
		"version never published":  {`,"agreement_version":"7.0"`, "never published"},
		"version that isn't one":   {`,"agreement_version":"one"`, "major.revision"},
		"language it doesn't have": {`,"agreement_version":"1.0","agreement_language":"en"`, "no text in that language"},
		"unknown language":         {`,"agreement_version":"1.0","agreement_language":"fr"`, "no text in that language"},
	} {
		rec := f.createProject(t, token, "badproject", c.more)
		if rec.Code/100 != 4 || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}

	full := `,"description":" What it does. ","support_email":"help@example.com","legal_name":"Ana Example","tax_id":"` + exampleCPF + `","agreement_version":"1.0"`
	rec := f.createProject(t, token, "fullproject", full)
	created := decodeAs[models.Project](t, rec, http.StatusCreated)
	if created.Description != "What it does." || created.SupportEmail == nil || *created.SupportEmail != "help@example.com" || created.ShowOnProfile {
		t.Errorf("created: %+v", created)
	}
	if body := rec.Body.String(); strings.Contains(body, "Ana Example") || strings.Contains(body, "77-35") {
		t.Errorf("the project tells who answers for it: %s", body)
	}
	if got := f.acceptances(t, owner.ID); got["project_agreement 1.0"] != string(models.LegalAcceptedAtProjectCreation) {
		t.Errorf("acceptances: %v", got)
	}
	wantProblem(t, f.do(t, http.MethodGet, "/projects/"+bare.ID.String()+"/agreement", token, ""), http.StatusOK, `"state":"accepted"`)
}

func TestLegalIdentityRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	var logs bytes.Buffer
	was := *telemetry.Log()
	*telemetry.Log() = *slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	t.Cleanup(func() { *telemetry.Log() = was })

	_, token := f.signUp(t, "maker@example.com")
	admin, adminToken := f.signUp(t, "admin@example.com")
	project := decodeAs[models.Project](t, f.createProject(t, token, "identified",
		`,"legal_name":"Ana Example","tax_id":"`+exampleCPF+`"`), http.StatusCreated)
	mustNoErrApp(t, "add admin", f.r.Projects.AddMember(t.Context(), models.ProjectMember{
		ProjectID: project.ID, ActorID: admin.ID, Role: models.ProjectRoleAdmin, Metadata: json.RawMessage(`{}`),
	}))
	path := "/projects/" + project.ID.String() + "/legal-identity"

	rec := f.do(t, http.MethodGet, path, token, "")
	wantProblem(t, rec, http.StatusOK, `"tax_id":"***.***.*77-35"`)
	wantProblem(t, rec, http.StatusOK, `"legal_name":"Ana Example"`)
	wantProblem(t, f.do(t, http.MethodGet, path, adminToken, ""), http.StatusForbidden, "insufficient-role")
	wantProblem(t, f.do(t, http.MethodPut, path, adminToken, `{"legal_name":"X","tax_id":"`+exampleCNPJ+`"}`), http.StatusForbidden, "insufficient-role")

	stored := f.scalar(t, `SELECT encrypted_tax_id FROM project_legal_identities WHERE project_id = $1`, project.ID)
	opened, err := testVault.DecryptPrivateKey(stored)
	mustNoErrApp(t, "open", err)
	if string(opened) != "11144477735" || strings.Contains(stored, "11144477735") {
		t.Errorf("stored as %q", stored)
	}

	wantProblem(t, f.do(t, http.MethodPut, path, token, `{"legal_name":"X","tax_id":"111.444.777-00"}`), http.StatusBadRequest, "valid CPF or CNPJ")
	wantProblem(t, f.do(t, http.MethodPut, path, token, `{"legal_name":"Acme Ltda","tax_id":"`+exampleCNPJ+`"}`), http.StatusOK, `"tax_id":"**.***.***/01DE-35"`)
	// Nobody but its own route shows it.
	for _, other := range []string{"/projects", "/projects/" + project.ID.String(), "/me/export", "/me/audit-log", "/projects/" + project.ID.String() + "/audit-log"} {
		rec := f.do(t, http.MethodGet, other, token, "")
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "Acme Ltda") || strings.Contains(rec.Body.String(), "DE-35") {
			t.Errorf("%s: %d %s", other, rec.Code, rec.Body.String())
		}
	}

	audited := f.scalar(t, `SELECT string_agg(a::text, ' ') FROM audit_log a`)
	if !strings.Contains(audited, string(models.AuditProjectLegalIdentitySet)) || !strings.Contains(audited, "cnpj") {
		t.Errorf("setting it isn't in the audit log")
	}
	for name, kept := range map[string]string{"audit log": audited, "logs": logs.String()} {
		for _, secret := range []string{"11144477735", exampleCPF, "77-35", "12ABC34501DE35", exampleCNPJ, "DE-35", "Ana Example", "Acme Ltda"} {
			if strings.Contains(kept, secret) {
				t.Errorf("%q is in the %s", secret, name)
			}
		}
	}

	rec = f.do(t, http.MethodDelete, "/projects/"+project.ID.String(), token, "")
	if rec.Code != http.StatusNoContent || f.scalar(t, `SELECT COUNT(*)::text FROM project_legal_identities`) != "0" {
		t.Errorf("deleting the project keeps who answered for it: %d", rec.Code)
	}
}

func TestCreateProjectSwitchOnRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	owner, token := f.signUp(t, "maker@example.com")
	f.requireLegal()
	details := `,"support_email":"help@example.com","legal_name":"Ana","tax_id":"` + exampleCPF + `"`

	wantProblem(t, f.createProject(t, token, "missing", ""), http.StatusBadRequest, `"fields":["support_email","legal_name","tax_id"]`)
	wantProblem(t, f.createProject(t, token, "missing", `,"support_email":"help@example.com"`), http.StatusBadRequest, `"fields":["legal_name","tax_id"]`)
	// Nothing to accept while the agreement is a draft.
	wantProblem(t, f.createProject(t, token, "before", details), http.StatusCreated, `"name":"Acme"`)

	f.publishAgreement(t, 1, time.Now().Add(time.Hour))
	f.publishAgreement(t, 2, time.Now().Add(2*time.Hour))
	wantProblem(t, f.createProject(t, token, "unticked", details), http.StatusBadRequest, `"documents":["project_agreement"]`)
	wantProblem(t, f.createProject(t, token, "outdated", details+`,"agreement_version":"1.0"`), http.StatusConflict, `"current_version":"2.0"`)
	if len(f.acceptances(t, owner.ID)) != 0 {
		t.Error("a refused project leaves no acceptance")
	}
	wantProblem(t, f.createProject(t, token, "ticked", details+`,"agreement_version":"2.0"`), http.StatusCreated, `"name":"Acme"`)
	// Accepting covers every project of the owner until the next major.
	wantProblem(t, f.createProject(t, token, "second", details), http.StatusCreated, `"name":"Acme"`)

	// An organization's project is its owner's to answer for.
	boss, bossToken := f.signUp(t, "boss@example.com")
	org, err := f.r.Organizations.Create(t.Context(), models.Organization{OwnerID: boss.ID, Name: "Org", Slug: "bossorg"})
	mustNoErrApp(t, "org", err)
	for actor, role := range map[uuid.UUID]models.OrganizationRole{boss.ID: models.OrganizationRoleOwner, owner.ID: models.OrganizationRoleAdmin} {
		mustNoErrApp(t, "member", f.r.Organizations.AddMember(t.Context(), models.OrganizationMember{OrganizationID: org.ID, ActorID: actor, Role: role}))
	}
	inOrg := details + `,"organization_id":"` + org.ID.String() + `"`
	wantProblem(t, f.createProject(t, token, "orgproject", inOrg+`,"agreement_version":"2.0"`), http.StatusConflict, "owner-agreement-required")
	rec := f.do(t, http.MethodPost, "/legal-documents/project_agreement/acceptances", bossToken, `{"version":"2.0"}`)
	wantProblem(t, rec, http.StatusOK, `"kind":"project_agreement"`)
	wantProblem(t, f.createProject(t, token, "orgproject", inOrg), http.StatusCreated, `"name":"Acme"`)
}

// The agreement isn't one of the documents an account or a project has.
func TestAgreementIsOnlyThePlatformsRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	f.publishAgreement(t, 1, time.Now().Add(-time.Hour))
	f.requireLegal()
	f.register(t, "free@example.com", legalTestPassword, nil)
	rec := f.do(t, http.MethodPost, "/auth/register", "", signUpBody("ticker@example.com", `[{"document":"project_agreement","version":"1.0","accepted":true}]`))
	wantProblem(t, rec, http.StatusBadRequest, "document must be one of")
	wantProblem(t, f.do(t, http.MethodGet, "/legal-documents/project_agreement", "", ""), http.StatusOK, `"version":"1.0"`)
	rec = f.do(t, http.MethodGet, "/projects/"+f.project.ID.String()+"/legal-documents/project_agreement", "", "")
	wantProblem(t, rec, http.StatusBadRequest, "document must be one of")

	// Late or not, it never holds back an account.
	token := decodeTokens(t, f.login(t, "free@example.com", legalTestPassword, nil), http.StatusOK).AccessToken
	wantProblem(t, f.do(t, http.MethodGet, "/me/legal-documents", token, ""), http.StatusOK, `"items":[]`)
	wantProblem(t, f.do(t, http.MethodGet, "/me/notifications", token, ""), http.StatusOK, "unread_count")
}

type overdueProblem struct {
	Type      string `json:"type"`
	Token     string `json:"data_access_token"`
	ExpiresIn int    `json:"data_access_expires_in"`
}

// A project whose owner is late takes no sign-in of any kind, lets people
// take their data and leave, and opens again as soon as the owner accepts.
func TestOverdueAgreementClosesTheProjectRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	project := &f.project.ID
	owner, ownerToken := f.signUp(t, "boss@example.com")
	f.giveProject(t, owner)
	f.register(t, "user@example.com", legalTestPassword, project)
	f.register(t, "leaver@example.com", legalTestPassword, project)
	f.provider.as("social", "social@example.com")
	decodeTokens(t, f.oauthSignIn(t, project), http.StatusCreated)
	session := decodeTokens(t, f.login(t, "user@example.com", legalTestPassword, project), http.StatusOK)
	f.publishAgreement(t, 1, time.Now().Add(-time.Minute))

	// Nothing closes while the switch is off.
	decodeTokens(t, f.login(t, "user@example.com", legalTestPassword, project), http.StatusOK)
	f.requireLegal()
	standing := "/projects/" + project.String() + "/agreement"
	wantProblem(t, f.do(t, http.MethodGet, standing, ownerToken, ""), http.StatusOK, `"state":"overdue"`)
	wantProblem(t, f.do(t, http.MethodGet, standing, ownerToken, ""), http.StatusOK, `"sign_in_blocked":true`)

	refused := func(what string, rec *httptest.ResponseRecorder, withToken bool) overdueProblem {
		t.Helper()
		p := decodeAs[overdueProblem](t, rec, http.StatusForbidden)
		if !strings.HasSuffix(p.Type, "/project-agreement-overdue") || (p.Token != "") != withToken {
			t.Fatalf("%s: %s", what, rec.Body.String())
		}
		return p
	}
	refused("login", f.login(t, "user@example.com", legalTestPassword, project), true)
	refresh := func() *httptest.ResponseRecorder {
		return f.do(t, http.MethodPost, "/auth/refresh", "", "", "Refresh-Token", session.RefreshToken)
	}
	refused("refresh", refresh(), true)
	f.provider.as("social", "social@example.com")
	refused("social login", f.oauthSignIn(t, project), true)
	f.provider.as("linker", "user@example.com")
	refused("social login to an existing account", f.oauthSignIn(t, project), true)
	f.provider.as("newcomer", "newcomer@example.com")
	refused("social sign-up", f.oauthSignIn(t, project), false)
	rec := f.do(t, http.MethodPost, "/auth/register"+scopeQuery(project), "", signUpBody("late@example.com", "[]"))
	refused("sign-up", rec, false)
	for _, email := range []string{"newcomer@example.com", "late@example.com"} {
		if f.countHumans(t, email, project) != 0 {
			t.Errorf("%s got an account in a closed project", email)
		}
	}
	// A wrong password learns nothing and gets nothing.
	wantProblem(t, f.login(t, "user@example.com", "Wr0ngPassword!", project), http.StatusUnauthorized, "invalid-credentials")
	// The platform's own accounts, the owner's among them, aren't closed.
	decodeTokens(t, f.login(t, "boss@example.com", legalTestPassword, nil), http.StatusOK)

	// Taking the data and leaving, and nothing else.
	leaving := refused("login", f.login(t, "leaver@example.com", legalTestPassword, project), true)
	if leaving.ExpiresIn != 900 {
		t.Errorf("the token lives %d seconds", leaving.ExpiresIn)
	}
	for _, route := range []string{"/me/notifications", "/auth/introspect", "/me/legal-documents"} {
		wantProblem(t, f.do(t, http.MethodGet, route, leaving.Token, ""), http.StatusUnauthorized, "invalid-token")
	}
	wantProblem(t, f.do(t, http.MethodPost, "/auth/change-password", leaving.Token, `{"current_password":"`+legalTestPassword+`","new_password":"N3wPassw0rd!x"}`), http.StatusUnauthorized, "invalid-token")
	wantProblem(t, f.do(t, http.MethodGet, "/me/export", leaving.Token, ""), http.StatusOK, "leaver@example.com")
	rec = f.do(t, http.MethodPost, "/auth/deactivate", leaving.Token, `{}`)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("deactivate: %d %s", rec.Code, rec.Body.String())
	}
	wantProblem(t, f.do(t, http.MethodGet, "/me/export", leaving.Token, ""), http.StatusUnauthorized, "")
	// Signing in would bring the account back, so a refused one must not.
	refused("login", f.login(t, "leaver@example.com", legalTestPassword, project), true)
	if f.scalar(t, `SELECT (deactivated_at IS NOT NULL)::text FROM actors WHERE email = 'leaver@example.com'`) != "true" {
		t.Error("a refused sign-in reactivated the account")
	}

	// The session that couldn't be refreshed is still good once it's open.
	rec = f.do(t, http.MethodPost, "/legal-documents/project_agreement/acceptances", ownerToken, `{"version":"1.0"}`)
	wantProblem(t, rec, http.StatusOK, `"source":"signed_in"`)
	decodeTokens(t, refresh(), http.StatusOK)
	decodeTokens(t, f.login(t, "user@example.com", legalTestPassword, project), http.StatusOK)
	wantProblem(t, f.do(t, http.MethodGet, standing, ownerToken, ""), http.StatusOK, `"state":"accepted"`)
}

// A data access token dies with the sessions of its account.
func TestDataAccessTokenEndsWithSessionsRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	project := &f.project.ID
	f.register(t, "user@example.com", legalTestPassword, project)
	f.publishAgreement(t, 1, time.Now().Add(-time.Minute))
	f.requireLegal()
	p := decodeAs[overdueProblem](t, f.login(t, "user@example.com", legalTestPassword, project), http.StatusForbidden)
	wantProblem(t, f.do(t, http.MethodGet, "/me/export", p.Token, ""), http.StatusOK, "user@example.com")
	user := f.actorByEmail(t, "user@example.com", project)
	mustNoErrApp(t, "end sessions", f.authnOps.Tokens.EndSessions(t.Context(), user, "password_reset"))
	wantProblem(t, f.do(t, http.MethodGet, "/me/export", p.Token, ""), http.StatusUnauthorized, "")
}

// The projects from before the agreement keep working through its first
// major, and a super admin's through all of them.
func TestWhoTheAgreementSparesRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	project := &f.project.ID
	owner, token := f.signUp(t, "boss@example.com")
	f.giveProject(t, owner)
	f.exec(t, `UPDATE projects SET agreement_migrated_at = NOW() WHERE id = $1`, project)
	f.register(t, "user@example.com", legalTestPassword, project)
	f.requireLegal()
	standing := func(want string) {
		t.Helper()
		wantProblem(t, f.do(t, http.MethodGet, "/projects/"+project.String()+"/agreement", token, ""), http.StatusOK, `"state":"`+want+`"`)
	}
	signIn := func() *httptest.ResponseRecorder { return f.login(t, "user@example.com", legalTestPassword, project) }

	standing("migrated")
	f.publishAgreement(t, 1, time.Now().Add(-time.Hour))
	standing("migrated")
	decodeTokens(t, signIn(), http.StatusOK)
	if got := f.acceptances(t, owner.ID); len(got) != 0 {
		t.Errorf("the migration must not make an acceptance up: %v", got)
	}

	f.publishAgreement(t, 2, time.Now().Add(time.Hour))
	standing("pending")
	decodeTokens(t, signIn(), http.StatusOK)
	wantProblem(t, f.do(t, http.MethodGet, "/me/legal-documents", token, ""), http.StatusOK, `"needs_acceptance":true`)
	wantProblem(t, f.do(t, http.MethodGet, "/me/legal-documents", token, ""), http.StatusOK, `"blocked":false`)
	f.publishAgreement(t, 3, time.Now().Add(-time.Second))
	standing("overdue")
	wantProblem(t, signIn(), http.StatusForbidden, "project-agreement-overdue")

	_, err := f.r.PlatformRoles.Give(t.Context(), owner.ID, models.PlatformRoleSuperAdmin, nil)
	mustNoErrApp(t, "super admin", err)
	standing("exempt")
	decodeTokens(t, signIn(), http.StatusOK)
}

func (f *unifiedFixture) directory(t *testing.T, query string) models.ListedProjectList {
	t.Helper()
	return decodeAs[models.ListedProjectList](t, f.do(t, http.MethodGet, "/directory/projects"+query, "", ""), http.StatusOK)
}

func names(list models.ListedProjectList) string {
	out := make([]string, len(list.Items))
	for i, p := range list.Items {
		out[i] = p.Name
	}
	return strings.Join(out, ",")
}

// wantSearches checks that the search only finds what is shown, and takes no
// pattern.
func (f *unifiedFixture) wantSearches(t *testing.T, searches map[string]string) {
	t.Helper()
	for q, want := range searches {
		if got := names(f.directory(t, "?q="+q)); got != want {
			t.Errorf("q=%s finds %q, want %q", q, got, want)
		}
	}
	wantProblem(t, f.do(t, http.MethodGet, "/directory/projects?q="+strings.Repeat("a", 101), "", ""), http.StatusBadRequest, "at most 100")
}

// wantPages checks that paging walks through all of it once.
func (f *unifiedFixture) wantPages(t *testing.T, all string) {
	t.Helper()
	var walked []string
	next := ""
	for range 5 {
		page := f.directory(t, "?limit=2"+next)
		walked = append(walked, names(page))
		if page.NextCursor == nil {
			break
		}
		next = "&cursor=" + page.NextCursor.String()
	}
	if got := strings.Join(walked, "|"); got != "Delta,Gamma|Beta,Alpha" {
		t.Errorf("pages: %s", got)
	}
	if got := names(f.directory(t, "?limit=1000")); got != all {
		t.Errorf("a limit out of range is brought into it: %s", got)
	}
	wantProblem(t, f.do(t, http.MethodGet, "/directory/projects?q="+strings.Repeat("a", 101), "", ""), http.StatusBadRequest, "at most 100")
}

func TestDirectoryRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	owner, token := f.signUp(t, "maker@example.com")
	f.exec(t, `UPDATE projects SET deleted_at = NOW() WHERE id = $1`, f.project.ID)
	secretOrg, err := f.r.Organizations.Create(t.Context(), models.Organization{OwnerID: owner.ID, Name: "Hushhush", Slug: "hushhush"})
	mustNoErrApp(t, "org", err)
	add := func(name, more string) uuid.UUID {
		t.Helper()
		id := uuid.NewV7()
		f.exec(t, `INSERT INTO projects (id, owner_id, brand_slug, name) VALUES ($1, $2, 'zzslug', $3)`, id, owner.ID, name)
		if more != "" {
			f.exec(t, `UPDATE projects SET `+more+` WHERE id = $1`, id)
		}
		return id
	}
	first := add("Alpha", `description = '100% cotton', support_email = 'zzsupport@example.com', logo_url = 'https://logo.test/a.png'`)
	add("Beta", `domain = 'zzpending.example.com', domain_token = 'zztoken'`)
	add("Gamma", `domain = 'gamma.example.com', domain_token = 'zztoken', domain_verified_at = NOW()`)
	inOrg := add("Delta", `organization_id = '`+secretOrg.ID.String()+`'`)
	gone := add("Deleted", `deleted_at = NOW()`)
	paused := add("Paused", `deactivated_at = NOW()`)
	f.exec(t, `INSERT INTO project_legal_identities (project_id, legal_name, tax_id_type, encrypted_tax_id) VALUES ($1, 'zzlegal', 'cpf', 'x')`, first)

	all := f.directory(t, "")
	if names(all) != "Delta,Gamma,Beta,Alpha" || all.NextCursor != nil {
		t.Fatalf("directory: %s, next %v", names(all), all.NextCursor)
	}

	// Exactly the public fields, and nothing of an unverified domain.
	raw := decodeAs[struct {
		Items []map[string]any `json:"items"`
	}](t, f.do(t, http.MethodGet, "/directory/projects", "", ""), http.StatusOK)
	for _, item := range raw.Items {
		if len(item) != 6 {
			t.Errorf("listed with other fields: %v", item)
		}
		for _, field := range []string{"id", "name", "description", "logo_url", "domain", "verified"} {
			if _, ok := item[field]; !ok {
				t.Errorf("%s is missing in %v", field, item)
			}
		}
		if item["verified"] != false || (item["domain"] != nil) != (item["name"] == "Gamma") {
			t.Errorf("verified or domain: %v", item)
		}
	}

	f.wantSearches(t, map[string]string{
		"ALPH": "Alpha", "cotton": "Alpha", "gamma.example": "Gamma", "%25": "Alpha", "_": "", "%5C": "",
		"zzpending": "", "zzslug": "", "zzsupport": "", "zztoken": "", "zzlegal": "", "maker": "", "hush": "",
		owner.ID.String(): "", secretOrg.ID.String(): "", "Deleted": "", "Paused": "", "Al%00pha%ff": "Alpha",
	})
	f.wantPages(t, names(all))

	// Its page. What isn't listed answers as what never was.
	page := func(id uuid.UUID) *httptest.ResponseRecorder {
		return f.do(t, http.MethodGet, "/directory/projects/"+id.String(), token, "")
	}
	wantProblem(t, page(first), http.StatusOK, `"terms_path":null`)
	wantProblem(t, page(inOrg), http.StatusOK, `"name":"Delta"`)
	if body := page(inOrg).Body.String(); strings.Contains(body, secretOrg.ID.String()) || strings.Contains(body, owner.ID.String()) {
		t.Errorf("the page tells whose it is: %s", body)
	}
	f.publishLegalAt(t, &first, time.Now().Add(time.Hour))
	wantProblem(t, page(first), http.StatusOK, `"terms_path":"/projects/`+first.String()+`/legal-documents/terms"`)
	unknown := uuid.New()
	want := strings.ReplaceAll(page(unknown).Body.String(), unknown.String(), "ID")
	for _, id := range []uuid.UUID{gone, paused} {
		rec := page(id)
		if rec.Code != http.StatusNotFound || strings.ReplaceAll(rec.Body.String(), id.String(), "ID") != want {
			t.Errorf("tells itself apart from an unknown project: %d %s", rec.Code, rec.Body.String())
		}
	}
}

func TestShowOnProfileRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	owner, token := f.signUp(t, "maker@example.com")
	admin, adminToken := f.signUp(t, "admin@example.com")
	handle := "maker"
	profile := func(visibility models.ProfileVisibility) {
		t.Helper()
		_, err := f.r.Profiles.Upsert(t.Context(), models.ActorProfile{
			ActorID: owner.ID, Handle: &handle, Visibility: visibility, Profile: json.RawMessage(`{}`), SchemaVersion: 1,
		})
		mustNoErrApp(t, "profile", err)
	}
	profile(models.ProfileVisibilityPublic)
	project := decodeAs[models.Project](t, f.createProject(t, token, "shown", ""), http.StatusCreated)
	f.createProject(t, token, "hidden", "")
	mustNoErrApp(t, "add admin", f.r.Projects.AddMember(t.Context(), models.ProjectMember{
		ProjectID: project.ID, ActorID: admin.ID, Role: models.ProjectRoleAdmin, Metadata: json.RawMessage(`{}`),
	}))
	path := "/projects/" + project.ID.String()
	shown := func(bearer string) *httptest.ResponseRecorder {
		return f.do(t, http.MethodGet, "/profiles/by-handle/maker/projects", bearer, "")
	}

	wantProblem(t, shown(""), http.StatusOK, `"items":[]`)
	wantProblem(t, f.do(t, http.MethodPatch, path, adminToken, `{"show_on_profile":true}`), http.StatusForbidden, "insufficient-role")
	wantProblem(t, f.do(t, http.MethodPatch, path, adminToken, `{"description":"By an admin"}`), http.StatusOK, `"description":"By an admin"`)
	wantProblem(t, f.do(t, http.MethodPatch, path, token, `{"show_on_profile":true}`), http.StatusOK, `"show_on_profile":true`)
	rec := shown("")
	wantProblem(t, rec, http.StatusOK, project.ID.String())
	if strings.Count(rec.Body.String(), `"brand_slug"`) != 1 {
		t.Errorf("only the project that was chosen: %s", rec.Body.String())
	}

	profile(models.ProfileVisibilityPrivate)
	wantProblem(t, shown(""), http.StatusNotFound, "not-found")
	wantProblem(t, shown(adminToken), http.StatusNotFound, "not-found")
	wantProblem(t, shown(token), http.StatusOK, project.ID.String())
	profile(models.ProfileVisibilityPublic)

	// An organization's project follows the organization, and moving a
	// project takes it off the profile.
	org, err := f.r.Organizations.Create(t.Context(), models.Organization{OwnerID: owner.ID, Name: "Org", Slug: "makerorg"})
	mustNoErrApp(t, "org", err)
	mustNoErrApp(t, "member", f.r.Organizations.AddMember(t.Context(), models.OrganizationMember{OrganizationID: org.ID, ActorID: owner.ID, Role: models.OrganizationRoleOwner}))
	wantProblem(t, f.do(t, http.MethodPost, path+":transfer", token, `{"target_organization_id":"`+org.ID.String()+`"}`), http.StatusOK, `"show_on_profile":false`)
	wantProblem(t, shown(""), http.StatusOK, `"items":[]`)
	wantProblem(t, f.do(t, http.MethodPatch, path, token, `{"show_on_profile":true}`), http.StatusBadRequest, "only a personal project")
	wantProblem(t, f.do(t, http.MethodPost, path+":transfer", token, `{"target_actor_id":"`+owner.ID.String()+`"}`), http.StatusOK, `"pending_transfer":null`)
	wantProblem(t, shown(""), http.StatusOK, `"items":[]`)
}

// Whatever changes what the directory shows purges it.
func TestDirectoryIsPurgedRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	f.register(t, "maker@example.com", legalTestPassword, nil)
	cached := httpcache.Middleware(f.router)
	do := func(method, path, token, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		cached.ServeHTTP(rec, req)
		if rec.Code/100 != 2 {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
		}
		return rec
	}
	has := func(rec *httptest.ResponseRecorder, header string) bool {
		return slices.Contains(strings.Split(rec.Header().Get(header), ","), cachetags.Directory)
	}
	credentials := `{"email":"maker@example.com","password":"` + legalTestPassword + `"}`
	rec := do(http.MethodPost, "/auth/login", "", credentials)
	if has(rec, httpcache.PurgeHeader) {
		t.Error("a plain login purges nothing")
	}
	token := decodeTokens(t, rec, http.StatusOK).AccessToken

	rec = do(http.MethodPost, "/projects", token, `{"name":"Acme","brand_slug":"purged"}`)
	created := decodeAs[models.Project](t, rec, http.StatusCreated)
	path := "/projects/" + created.ID.String()
	for _, page := range []string{"/directory/projects", "/directory/projects/" + created.ID.String()} {
		if got := do(http.MethodGet, page, "", ""); !has(got, httpcache.TagHeader) {
			t.Errorf("%s can't be purged: %v", page, got.Header())
		}
	}
	changes := map[string]*httptest.ResponseRecorder{
		"create":     rec,
		"update":     do(http.MethodPatch, path, token, `{"description":"New"}`),
		"domain":     do(http.MethodPut, path+"/domain", token, `{"domain":"acme.example.com"}`),
		"deactivate": do(http.MethodPost, "/auth/deactivate", token, `{"confirm_project_names":["Acme"]}`),
	}
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
	back := do(http.MethodPost, "/auth/login", "", credentials)
	changes["reactivate"] = back
	changes["delete"] = do(http.MethodDelete, path, decodeTokens(t, back, http.StatusOK).AccessToken, "")
	for name, rec := range changes {
		if !has(rec, httpcache.PurgeHeader) {
			t.Errorf("%s leaves the directory as it was: %v", name, rec.Header())
		}
	}
}

// TestAgreementLanguagesRealDB — the agreement is shown and accepted in
// either language, over HTTP.
func TestAgreementLanguagesRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	owner, token := f.signUp(t, "maker@example.com")
	mustNoErrApp(t, "publish", database.NewPGXTxRunner(f.pool).WithinTx(t.Context(), func(ctx context.Context) error {
		_, err := f.r.Legal.Publish(ctx, models.LegalDocument{
			Kind: models.LegalProjectAgreement, Version: models.LegalVersion{Major: 1}, Change: models.LegalMajor,
			Summary: "Primeira.", Content: "Texto", ContentHash: "hash-pt", EffectiveAt: time.Now(),
			Languages: []models.LegalText{{Language: models.LegalEnglish, Summary: "First.", Content: "Text", ContentHash: "hash-en"}},
		})
		return err
	}))
	rec := f.do(t, http.MethodGet, "/legal-documents/project_agreement", "", "")
	wantProblem(t, rec, http.StatusOK, `"content":"Texto"`)
	wantProblem(t, rec, http.StatusOK, `"languages":[{"language":"pt","summary":"Primeira.","content":"Texto","content_hash":"hash-pt"},{"language":"en","summary":"First.","content":"Text","content_hash":"hash-en"}]`)

	wantProblem(t, f.createProject(t, token, "inenglish", `,"agreement_version":"1.0","agreement_language":"en"`), http.StatusCreated, `"name":"Acme"`)
	exported, err := f.r.Actors.ListExportLegalAcceptances(t.Context(), owner.ID)
	mustNoErrApp(t, "export", err)
	if len(exported) != 1 || exported[0].Language != models.LegalEnglish || exported[0].ContentHash != "hash-en" {
		t.Errorf("got %+v", exported)
	}

	_, otherToken := f.signUp(t, "other@example.com")
	path := "/legal-documents/project_agreement/acceptances"
	wantProblem(t, f.do(t, http.MethodPost, path, otherToken, `{"version":"1.0","language":"fr"}`), http.StatusBadRequest, "no text in that language")
	rec = f.do(t, http.MethodPost, path, otherToken, `{"version":"1.0"}`)
	wantProblem(t, rec, http.StatusOK, `"language":"pt"`)
	wantProblem(t, rec, http.StatusOK, `"content_hash":"hash-pt"`)
}
