package audit_log_test

import (
	"IdentityX/internal/testsetup/api"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	spec "IdentityX"
	"IdentityX/internal/features/audit_log"
	"IdentityX/models"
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
	if !slices.Equal(declared, audit_log.Actions()) {
		t.Fatalf("spec: %v\ncatalog: %v", declared, audit_log.Actions())
	}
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
	f := api.New(t)
	const email, password = "maria@example.com", "S3curePassw0rd!"
	pid := &f.App.ID
	f.Register(t, email, password, pid)
	api.WantProblem(t, f.Login(t, email, "wrong-Passw0rd!", pid), http.StatusUnauthorized, "invalid-credentials")
	api.WantProblem(t, f.Login(t, "nobody@example.com", password, pid), http.StatusUnauthorized, "invalid-credentials")

	body := `{"email":"` + email + `","password":"` + password + `"}`
	tokens := api.DecodeTokens(t, f.Do(t, http.MethodPost, "/auth/login"+api.ScopeQuery(pid), "", body,
		"User-Agent", "Mozilla/5.0 (Test)", "X-Forwarded-For", "6.6.6.6"), http.StatusOK)
	rec := f.Do(t, http.MethodPost, "/auth/refresh", "", "", "Refresh-Token", tokens.RefreshToken)
	tokens = api.DecodeTokens(t, rec, http.StatusOK)

	mine := f.AuditLog(t, "/me/audit-log", tokens.AccessToken)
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
	owner, err := f.DB.GetActorByID(t.Context(), f.App.OwnerID)
	api.Must(t, "owner", err)
	ownerTokens, err := f.Authn.Tokens.Mint(t.Context(), owner)
	api.Must(t, "mint owner", err)
	f.Exec("UPDATE actors SET password_hash = 'x' WHERE id = $1", owner.ID)
	f.Authn.Audit.Observe(t.Context(), audit_log.ByUser(models.AuditUserLogin, owner))
	path := "/projects/" + f.App.ID.String() + "/audit-log"
	project := f.AuditLog(t, path, ownerTokens.AccessToken)
	want = []string{"user.token_refreshed success", "user.login success", "user.login failure", "user.login failure", "user.signed_up success"}
	if got := summary(project); !slices.Equal(got, want) {
		t.Fatalf("project view: %v, want %v", got, want)
	}
	if project.Items[2].TargetID != nil {
		t.Fatal("an attempt with an unknown email names no account")
	}

	// Neither the emails nor the passwords typed are anywhere in it.
	var raw string
	api.Must(t, "dump", f.Pool.QueryRow(t.Context(), `SELECT string_agg(a::text, ' ') FROM audit_log a`).Scan(&raw))
	for _, secret := range []string{email, "nobody@example.com", password, "wrong-Passw0rd!", tokens.AccessToken, tokens.RefreshToken} {
		if strings.Contains(raw, secret) {
			t.Fatalf("%q is in the audit log", secret)
		}
	}

	// Paging and filters over HTTP.
	page := f.AuditLog(t, path+"?limit=2&action=user.login", ownerTokens.AccessToken)
	if len(page.Items) != 2 || page.NextCursor == nil {
		t.Fatalf("first page: %+v", page)
	}
	page = f.AuditLog(t, path+"?limit=2&action=user.login&cursor="+page.NextCursor.String(), ownerTokens.AccessToken)
	if len(page.Items) != 1 || page.NextCursor != nil {
		t.Fatalf("last page: %+v", page)
	}
	api.WantProblem(t, f.Do(t, http.MethodGet, path+"?action=nope", ownerTokens.AccessToken, ""), http.StatusBadRequest, "validation")

	// Everybody else is refused.
	api.WantProblem(t, f.Do(t, http.MethodGet, path, tokens.AccessToken, ""), http.StatusForbidden, "insufficient-role")
	api.WantProblem(t, f.Do(t, http.MethodGet, path, "", ""), http.StatusUnauthorized, "unauthenticated")
	api.WantProblem(t, f.Do(t, http.MethodGet, "/audit-log", ownerTokens.AccessToken, ""), http.StatusForbidden, "insufficient-role")
	api.WantProblem(t, f.Do(t, http.MethodGet, "/audit-log", tokens.AccessToken, ""), http.StatusUnauthorized, "platform-only")
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		if rec := f.Do(t, method, path, ownerTokens.AccessToken, "{}"); rec.Code != http.StatusMethodNotAllowed && rec.Code != http.StatusNotFound {
			t.Fatalf("%s %s answered %d", method, path, rec.Code)
		}
	}

	// The data export carries the user's own entries.
	rec = f.Do(t, http.MethodGet, "/me/export", tokens.AccessToken, "")
	var export models.AccountDataExport
	api.Must(t, "decode export", json.Unmarshal(rec.Body.Bytes(), &export))
	if len(export.AuditLog) != 4 {
		t.Fatalf("export has %d audit entries, want 4", len(export.AuditLog))
	}

	if rec := f.Do(t, http.MethodPost, "/auth/logout", tokens.AccessToken, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("logout: %d %s", rec.Code, rec.Body.String())
	}
	if got := summary(f.AuditLog(t, path+"?action=user.logout", ownerTokens.AccessToken)); len(got) != 1 {
		t.Fatalf("logout entries: %v", got)
	}
}

// TestOAuthEventsAreAuditedRealDB — a first sign-in with a provider is a
// sign-up and a login, and linking a second one is recorded too.
func TestOAuthEventsAreAuditedRealDB(t *testing.T) {
	f := api.New(t)
	f.Provider.As("sub-1", "ana@example.com")
	rec := f.OauthSignIn(t, &f.App.ID)
	api.DecodeTokens(t, rec, http.StatusCreated)
	actor := f.ActorByEmail(t, "ana@example.com", &f.App.ID)
	entries, err := f.DB.ExportUserAuditEntries(t.Context(), actor.ID)
	api.Must(t, "entries", err)
	got := summary(models.AuditEntryList{Items: entries})
	if want := []string{"user.login success", "user.signed_up success"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if after := string(*entries[0].After); !strings.Contains(after, "google") {
		t.Fatalf("the method is missing: %s", after)
	}

	// Somebody else's provider account, claiming the same email unproven.
	f.Provider.AsUnverified("sub-2", "ana@example.com")
	api.WantProblem(t, f.OauthSignIn(t, &f.App.ID), http.StatusUnauthorized, "oauth-email-unverified")
	entries, err = f.DB.ExportUserAuditEntries(t.Context(), actor.ID)
	api.Must(t, "entries", err)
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
	f := api.New(t)
	key := f.APIKeyOf(t, f.Service(t, f.App.ID))
	f.Register(t, email, password, &f.App.ID)
	attempt := func(password string) *httptest.ResponseRecorder {
		body := `{"email":"` + email + `","password":"` + password + `"}`
		return f.Do(t, http.MethodPost, "/auth/login"+api.ScopeQuery(&f.App.ID), "", body, "X-Client-IP", user, "X-Client-IP-Key", key)
	}
	for range 10 {
		api.WantProblem(t, attempt("wrong-Passw0rd!"), http.StatusUnauthorized, "invalid-credentials")
	}
	for range 20 {
		api.WantProblem(t, attempt(password), http.StatusTooManyRequests, "rate-limited")
	}

	// The refusal is recorded after its answer.
	const refusals = `SELECT count(*) FROM audit_log WHERE after->>'reason' = 'rate_limited'`
	var n int
	for deadline := time.Now().Add(10 * time.Second); n == 0 && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		api.Must(t, "count refusals", f.Pool.QueryRow(t.Context(), refusals).Scan(&n))
	}
	actor := f.ActorByEmail(t, email, &f.App.ID)
	entries, err := f.DB.ExportUserAuditEntries(t.Context(), actor.ID)
	api.Must(t, "entries", err)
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
