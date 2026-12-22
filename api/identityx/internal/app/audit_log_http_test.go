package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	spec "IdentityX"
	"IdentityX/internal/audit"
	"IdentityX/internal/authz"
	"IdentityX/internal/features/api_keys"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/features/verification"
	"IdentityX/internal/jobs"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
)

// TestAuditActionsMatchSpec — the spec declares every action the log can
// record, and nothing else.
func TestAuditActionsMatchSpec(t *testing.T) {
	_, rest, ok := strings.Cut(string(spec.OpenAPISpec), "\n    AuditAction:\n")
	if !ok {
		t.Fatal("no AuditAction schema in the spec")
	}
	_, rest, _ = strings.Cut(rest, "enum:\n")
	var declared []models.AuditAction
	for line := range strings.Lines(rest) {
		value, isItem := strings.CutPrefix(strings.TrimSpace(line), "- ")
		if !isItem {
			break
		}
		declared = append(declared, models.AuditAction(value))
	}
	slices.Sort(declared)
	if !slices.Equal(declared, audit.Actions()) {
		t.Fatalf("spec: %v\ncatalog: %v", declared, audit.Actions())
	}
}

// TestWorkerRunsEveryPeriodicJob — on Cloudflare the Worker's cron starts
// the periodic jobs, from a list of its own.
func TestWorkerRunsEveryPeriodicJob(t *testing.T) {
	src, err := os.ReadFile("../../cloudflare/src/index.ts")
	mustNoErrApp(t, "read the Worker", err)
	crons := regexp.MustCompile(`(?s)PERIODIC: Record<string, string\[\]> = \{(.*?)\n\};`).FindString(string(src))
	for _, p := range jobs.Periodic(time.Hour) {
		if !strings.Contains(crons, `"`+p.Job.Kind()+`"`) {
			t.Errorf("the Worker never runs %s", p.Job.Kind())
		}
	}
}

// TestBuildRefusesAHalfWiredFeature — a nil audit log records nothing, and a
// nil verification hears of nothing, so forgetting one must not go unnoticed.
func TestBuildRefusesAHalfWiredFeature(t *testing.T) {
	log, verifications := audit.New(nil, nil), verification.New(verification.Deps{})
	for lacks, deps := range map[string]projects.Deps{
		"Audit":        {Verification: verifications},
		"Verification": {Audit: log},
	} {
		err := requireWiring(operations{projects: projects.New(deps)})
		if err == nil || !strings.Contains(err.Error(), "projects feature lacks "+lacks) {
			t.Fatalf("err = %v, want it to name the feature and %s", err, lacks)
		}
	}
	mustNoErrApp(t, "with both", requireWiring(operations{projects: projects.New(projects.Deps{Audit: log, Verification: verifications})}))
}

func (f *unifiedFixture) auditLog(t *testing.T, path, bearer string) models.AuditEntryList {
	t.Helper()
	rec := f.do(t, http.MethodGet, path, bearer, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body.String())
	}
	var out models.AuditEntryList
	mustNoErrApp(t, "decode audit log", json.Unmarshal(rec.Body.Bytes(), &out))
	return out
}

func summary(l models.AuditEntryList) []string {
	out := make([]string, 0, len(l.Items))
	for _, e := range l.Items {
		out = append(out, string(e.Action)+" "+string(e.Outcome))
	}
	return out
}

// TestAccountEventsAreAuditedRealDB drives sign-up, logins, a refresh and a
// logout over HTTP, and reads them back through the routes.
func TestAccountEventsAreAuditedRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	const email, password = "maria@example.com", "S3curePassw0rd!"
	pid := &f.project.ID
	f.register(t, email, password, pid)
	wantProblem(t, f.login(t, email, "wrong-Passw0rd!", pid), http.StatusUnauthorized, "invalid-credentials")
	wantProblem(t, f.login(t, "nobody@example.com", password, pid), http.StatusUnauthorized, "invalid-credentials")

	body := `{"email":"` + email + `","password":"` + password + `"}`
	tokens := decodeTokens(t, f.do(t, http.MethodPost, "/auth/login"+scopeQuery(pid), "", body,
		"User-Agent", "Mozilla/5.0 (Test)", "X-Forwarded-For", "6.6.6.6"), http.StatusOK)
	rec := f.do(t, http.MethodPost, "/auth/refresh", "", "", "Refresh-Token", tokens.RefreshToken)
	tokens = decodeTokens(t, rec, http.StatusOK)

	mine := f.auditLog(t, "/me/audit-log", tokens.AccessToken)
	want := []string{"user.token_refreshed success", "user.login success", "user.login failure", "user.signed_up success"}
	if got := summary(mine); !slices.Equal(got, want) {
		t.Fatalf("own view: %v, want %v", got, want)
	}
	login := mine.Items[1]
	// httptest's peer; the kit's stack, which reads the edge's header, is
	// covered in clientinfo.
	if login.IP == nil || *login.IP != "192.0.2.1" || login.UserAgent == nil || *login.UserAgent != "Mozilla/5.0 (Test)" {
		t.Fatalf("client of the login: ip %v, user agent %v", login.IP, login.UserAgent)
	}

	// The project's owner sees them all, the unknown email's attempt too;
	// their own login to IdentityX is not the project's business.
	owner, err := f.r.Actors.GetByID(t.Context(), f.project.OwnerID)
	mustNoErrApp(t, "owner", err)
	ownerTokens, err := f.authnOps.Tokens.Mint(t.Context(), owner)
	mustNoErrApp(t, "mint owner", err)
	_, err = f.pool.Exec(t.Context(), `INSERT INTO org_members (actor_id, organization_id, role) VALUES ($1, $2, 'owner')`, owner.ID, f.project.OrganizationID)
	mustNoErrApp(t, "owner's membership", err)
	hash := "x"
	mustNoErrApp(t, "owner has a password", f.r.Actors.UpdatePasswordHash(t.Context(), owner.ID, hash))
	f.authnOps.Audit.Observe(t.Context(), audit.ByUser(models.AuditUserLogin, owner))
	path := "/projects/" + f.project.ID.String() + "/audit-log"
	project := f.auditLog(t, path, ownerTokens.AccessToken)
	want = []string{"user.token_refreshed success", "user.login success", "user.login failure", "user.login failure", "user.signed_up success"}
	if got := summary(project); !slices.Equal(got, want) {
		t.Fatalf("project view: %v, want %v", got, want)
	}
	if project.Items[2].TargetID != nil {
		t.Fatal("an attempt with an unknown email names no account")
	}

	// Neither the emails nor the passwords typed are anywhere in it.
	var raw string
	mustNoErrApp(t, "dump", f.pool.QueryRow(t.Context(), `SELECT string_agg(a::text, ' ') FROM audit_log a`).Scan(&raw))
	for _, secret := range []string{email, "nobody@example.com", password, "wrong-Passw0rd!", tokens.AccessToken, tokens.RefreshToken} {
		if strings.Contains(raw, secret) {
			t.Fatalf("%q is in the audit log", secret)
		}
	}

	// Paging and filters over HTTP.
	page := f.auditLog(t, path+"?limit=2&action=user.login", ownerTokens.AccessToken)
	if len(page.Items) != 2 || page.NextCursor == nil {
		t.Fatalf("first page: %+v", page)
	}
	page = f.auditLog(t, path+"?limit=2&action=user.login&cursor="+page.NextCursor.String(), ownerTokens.AccessToken)
	if len(page.Items) != 1 || page.NextCursor != nil {
		t.Fatalf("last page: %+v", page)
	}
	wantProblem(t, f.do(t, http.MethodGet, path+"?action=nope", ownerTokens.AccessToken, ""), http.StatusBadRequest, "validation")

	// Everybody else is refused.
	wantProblem(t, f.do(t, http.MethodGet, path, tokens.AccessToken, ""), http.StatusForbidden, "insufficient-role")
	wantProblem(t, f.do(t, http.MethodGet, path, "", ""), http.StatusUnauthorized, "unauthenticated")
	wantProblem(t, f.do(t, http.MethodGet, "/audit-log", ownerTokens.AccessToken, ""), http.StatusForbidden, "insufficient-role")
	wantProblem(t, f.do(t, http.MethodGet, "/audit-log", tokens.AccessToken, ""), http.StatusUnauthorized, "platform-only")
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		if rec := f.do(t, method, path, ownerTokens.AccessToken, "{}"); rec.Code != http.StatusMethodNotAllowed && rec.Code != http.StatusNotFound {
			t.Fatalf("%s %s answered %d", method, path, rec.Code)
		}
	}

	// The data export carries the user's own entries.
	rec = f.do(t, http.MethodGet, "/me/export", tokens.AccessToken, "")
	var export models.AccountDataExport
	mustNoErrApp(t, "decode export", json.Unmarshal(rec.Body.Bytes(), &export))
	if len(export.AuditLog) != 4 {
		t.Fatalf("export has %d audit entries, want 4", len(export.AuditLog))
	}

	if rec := f.do(t, http.MethodPost, "/auth/logout", tokens.AccessToken, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("logout: %d %s", rec.Code, rec.Body.String())
	}
	if got := summary(f.auditLog(t, path+"?action=user.logout", ownerTokens.AccessToken)); len(got) != 1 {
		t.Fatalf("logout entries: %v", got)
	}
}

// TestOAuthEventsAreAuditedRealDB — a first sign-in with a provider is a
// sign-up and a login, and linking a second one is recorded too.
func TestOAuthEventsAreAuditedRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	f.provider.as("sub-1", "ana@example.com")
	rec := f.oauthSignIn(t, &f.project.ID)
	decodeTokens(t, rec, http.StatusCreated)
	actor := f.actorByEmail(t, "ana@example.com", &f.project.ID)
	entries, err := f.r.AuditLog.ExportUser(t.Context(), actor.ID)
	mustNoErrApp(t, "entries", err)
	got := summary(models.AuditEntryList{Items: entries})
	if want := []string{"user.login success", "user.signed_up success"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if after := string(*entries[0].After); !strings.Contains(after, "google") {
		t.Fatalf("the method is missing: %s", after)
	}

	// Somebody else's provider account, claiming the same email unproven.
	f.provider.asUnverified("sub-2", "ana@example.com")
	wantProblem(t, f.oauthSignIn(t, &f.project.ID), http.StatusConflict, "email-taken-for-scope")
	entries, err = f.r.AuditLog.ExportUser(t.Context(), actor.ID)
	mustNoErrApp(t, "entries", err)
	if len(entries) != 3 || entries[0].Outcome != models.AuditFailure || entries[0].ActorID != nil {
		t.Fatalf("the refused sign-in isn't recorded: %+v", entries[0])
	}
}

// TestRefusedLoginsAreAuditedOnceRealDB — once an address runs out of
// attempts, the refusal is recorded as a failed login, but only the first of
// many. The entry has the IP the limit counted by: the user's, as the
// project's server named it with its API key.
func TestRefusedLoginsAreAuditedOnceRealDB(t *testing.T) {
	const email, password, user = "ana@example.com", "S3cure!pass", "198.51.100.4"
	f := newUnifiedFixture(t)
	owner, err := f.r.Actors.GetByID(t.Context(), f.project.OwnerID)
	mustNoErrApp(t, "owner", err)
	keys := api_keys.New(api_keys.Deps{
		HmacSecret: []byte("k"), Actors: f.r.Actors, APIKeys: f.r.APIKeys, Projects: f.r.Projects,
		Authz: authz.New(f.r.Organizations, f.r.Projects, f.r.PlatformRoles), Audit: f.r.Audit(), Tx: database.NewPGXTxRunner(f.pool),
	})
	_, err = f.pool.Exec(t.Context(), `INSERT INTO org_members (actor_id, organization_id, role) VALUES ($1, $2, 'owner')`, owner.ID, f.project.OrganizationID)
	mustNoErrApp(t, "owner's membership", err)
	_, raw, err := keys.Create(models.WithIdentity(t.Context(), &models.Identity{Sub: models.Subject{ID: owner.ID, Type: owner.Type}}),
		models.CreateAPIKeyInput{Name: "server", ProjectID: &f.project.ID})
	mustNoErrApp(t, "create key", err)
	f.register(t, email, password, &f.project.ID)
	attempt := func(password string) *httptest.ResponseRecorder {
		body := `{"email":"` + email + `","password":"` + password + `"}`
		return f.do(t, http.MethodPost, "/auth/login"+scopeQuery(&f.project.ID), "", body, "X-Client-IP", user, "X-Client-IP-Key", raw)
	}
	for range 10 {
		wantProblem(t, attempt("wrong-Passw0rd!"), http.StatusUnauthorized, "invalid-credentials")
	}
	for range 20 {
		wantProblem(t, attempt(password), http.StatusTooManyRequests, "rate-limited")
	}

	// The refusal is recorded after its answer.
	const refusals = `SELECT count(*) FROM audit_log WHERE after->>'reason' = 'rate_limited'`
	var n int
	for deadline := time.Now().Add(10 * time.Second); n == 0 && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		mustNoErrApp(t, "count refusals", f.pool.QueryRow(t.Context(), refusals).Scan(&n))
	}
	actor := f.actorByEmail(t, email, &f.project.ID)
	entries, err := f.r.AuditLog.ExportUser(t.Context(), actor.ID)
	mustNoErrApp(t, "entries", err)
	failed := 0
	for _, e := range entries {
		if e.Action != models.AuditUserLogin {
			continue
		}
		failed++
		if e.Outcome != models.AuditFailure || e.Important || e.ActorID != nil || e.IP == nil || *e.IP != user {
			t.Errorf("entry = %+v, IP %v; want a routine failure from %s with no actor", e, e.IP, user)
		}
	}
	if n != 1 || failed != 11 {
		t.Fatalf("%d refusals among %d failed logins, want 1 among 11", n, failed)
	}
}
