package reports_test

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"uuid"

	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
)

// reportFrom sends a report from an address.
func reportFrom(t *testing.T, f *api.API, addr, body string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/reports", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	req.RemoteAddr = addr + ":1234"
	rec := httptest.NewRecorder()
	f.Handler.ServeHTTP(rec, req)
	return rec
}

type reportFixture struct {
	*api.API

	admin                  *models.Actor
	adminToken, ownerToken string
	pretender              models.Project
}

// newReportFixture has a project with a verified domain, another with an
// unverified one, and an admin of the platform.
func newReportFixture(t *testing.T) *reportFixture {
	t.Helper()
	f := &reportFixture{API: api.New(t)}
	owner, ownerToken := f.SignUp(t, "owner@example.com")
	f.ownerToken = ownerToken
	f.GiveProject(t, owner)
	f.Exec(`UPDATE projects SET domain = 'shop.example', domain_token = 't', domain_verified_at = NOW() WHERE id = $1`, f.App.ID)
	f.pretender = api.DecodeAs[models.Project](t, f.CreateProject(t, ownerToken, "pretender", `,"domain":"unverified.example"`), http.StatusCreated)
	f.admin, f.adminToken = f.PlatformAdmin(t, "admin@example.com", models.PlatformRoleAdmin)
	f.PlatformAdmin(t, "support@example.com", models.PlatformRoleSupport)
	return f
}

func (f *reportFixture) list(t *testing.T, query string) models.ReportList {
	t.Helper()
	return api.DecodeAs[models.ReportList](t, f.Do(t, http.MethodGet, "/reports"+query, f.adminToken, ""), http.StatusOK)
}

func (f *reportFixture) report(t *testing.T, addr, body string) {
	t.Helper()
	rec := reportFrom(t, f.API, addr, body)
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("the answer tells the reports apart: %d %s", rec.Code, rec.Body.String())
	}
}

func text[T interface{ String() string }](v *T) string {
	if v == nil {
		return ""
	}
	return (*v).String()
}

func TestReportMatchesTheProjectRealDB(t *testing.T) {
	f := newReportFixture(t)
	mine, ghost := f.App.ID.String(), uuid.New().String()
	for i, c := range []struct{ target, project, website string }{
		{`"project_id":"` + mine + `"`, mine, ""},
		{`"website":"https://www.Shop.example/checkout?x=1"`, mine, "www.shop.example"},
		{`"website":"unverified.example"`, "", "unverified.example"}, // it proves nothing about the project
		{`"website":"notshop.example"`, "", "notshop.example"},
		{`"project_id":"` + ghost + `"`, ghost, ""},
	} {
		f.report(t, "203.0.113."+strconv.Itoa(i+1), `{`+c.target+`,"reason":"scam"}`)
		got := f.list(t, "?limit=1").Items[0]
		website := ""
		if got.Website != nil {
			website = *got.Website
		}
		if text(got.ProjectID) != c.project || website != c.website || got.Status != models.ReportOpen || (got.ProjectName != nil) != (c.project == mine) {
			t.Errorf("%s was kept as %+v", c.target, got)
		}
	}
	if f.Scalar(t, `SELECT COUNT(*)::text FROM bans`) != "0" {
		t.Error("a report banned something")
	}
}

func TestReportIsCheckedRealDB(t *testing.T) {
	f := newReportFixture(t)
	for body, want := range map[string]string{
		`{"reason":"scam"}`:                             "project_id or website",
		`{"website":" ","reason":"scam"}`:               "project_id or website",
		`{"website":"shop.example"}`:                    "reason",
		`{"website":"shop.example","reason":"dislike"}`: "reason",
		`{"website":"not a site","reason":"scam"}`:      "invalid-domain",
		`{"website":"shop.example","reason":"scam","details":"` + strings.Repeat("a", 4001) + `"}`: "details",
		`{"website":"shop.example","reason":"scam","contact_email":"nobody"}`:                      "contact_email",
	} {
		rec := reportFrom(t, f.API, "203.0.113.200", body)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body.String())
		}
	}
	f.report(t, "203.0.113.200", `{"website":"shop.example","reason":"scam","details":" <script>alert(1)</script>\u0000 "}`)
	if got := f.list(t, "").Items[0]; got.Details != "<script>alert(1)</script>" || got.ContactEmail != nil {
		t.Errorf("kept as %+v", got)
	}
}

func TestReportListRealDB(t *testing.T) {
	f := newReportFixture(t)
	for i, reason := range []string{"scam", "other", "privacy", "other"} {
		f.report(t, "203.0.113."+strconv.Itoa(i+1), `{"website":"shop.example","reason":"`+reason+`"}`)
	}
	all := f.list(t, "")
	page := f.list(t, "?limit=2")
	next := f.list(t, "?limit=2&cursor="+text(page.NextCursor))
	if len(all.Items) != 4 || all.NextCursor != nil || len(page.Items) != 2 || len(next.Items) != 2 || next.Items[0].ID != all.Items[2].ID || next.NextCursor != nil {
		t.Errorf("all %+v, page %+v, next %+v", all, page, next)
	}
	for query, want := range map[string]int{"reason=other": 2, "status=resolved": 0, "project_id=" + f.App.ID.String(): 4, "project_id=" + f.pretender.ID.String(): 0} {
		if got := f.list(t, "?"+query); len(got.Items) != want {
			t.Errorf("%s: %d reports, want %d", query, len(got.Items), want)
		}
	}
	f.Want(t, http.MethodGet, "/reports?status=lost", f.adminToken, "", http.StatusBadRequest, "status")
}

func TestHandleReportRealDB(t *testing.T) {
	f := newReportFixture(t)
	f.report(t, "203.0.113.1", `{"website":"shop.example","reason":"scam"}`)
	one := "/reports/" + f.list(t, "").Items[0].ID.String()
	f.Want(t, http.MethodPatch, one, f.adminToken, `{"status":"reviewing","note":"Asked them."}`, http.StatusOK, `"note":"Asked them."`)
	done := api.DecodeAs[models.Report](t, f.Do(t, http.MethodPatch, one, f.adminToken, `{"status":"resolved"}`), http.StatusOK)
	if done.Status != models.ReportResolved || done.Note != "Asked them." || text(done.HandledBy) != f.admin.ID.String() || done.HandledAt == nil {
		t.Errorf("handled: %+v", done)
	}
	f.Want(t, http.MethodPatch, one, f.adminToken, `{"status":"resolved","note":null}`, http.StatusOK, `"note":""`)
	f.Want(t, http.MethodPatch, one, f.adminToken, `{"status":"banned"}`, http.StatusBadRequest, "status")
	f.Want(t, http.MethodPatch, "/reports/"+uuid.New().String(), f.adminToken, `{"status":"resolved"}`, http.StatusNotFound, "not-found")
	for _, path := range []string{"/reports", one} {
		f.Want(t, http.MethodGet, path, f.ownerToken, "", http.StatusForbidden, "insufficient-role")
		f.Want(t, http.MethodGet, path, "", "", http.StatusUnauthorized, "")
	}
	f.Want(t, http.MethodPatch, one, f.ownerToken, `{"status":"dismissed"}`, http.StatusForbidden, "insufficient-role")
}

// Only the platform's admins hear of a report, and only the report has what
// the reporter sent.
func TestReportStaysSecretRealDB(t *testing.T) {
	f := newReportFixture(t)
	f.report(t, "203.0.113.1", `{"project_id":"`+f.App.ID.String()+`","reason":"scam","details":"They lied.","contact_email":"who@example.com"}`)
	one := "/reports/" + f.list(t, "").Items[0].ID.String()
	f.Want(t, http.MethodPatch, one, f.adminToken, `{"status":"resolved","note":"Asked them."}`, http.StatusOK, "who@example.com")

	if got := f.Scalar(t, `SELECT string_agg(DISTINCT a.email, ' ') FROM notifications n JOIN actors a ON a.id = n.actor_id WHERE n.kind = 'project_report'`); got != "admin@example.com" {
		t.Errorf("told: %s", got)
	}
	for _, path := range []string{"/projects/" + f.App.ID.String() + "/audit-log", "/me/audit-log", "/me/export", "/me/notifications"} {
		if body := f.Want(t, http.MethodGet, path, f.ownerToken, "", http.StatusOK, "").Body.String(); strings.Contains(body, "report") {
			t.Errorf("%s tells the owner: %s", path, body)
		}
	}
	entries := f.Scalar(t, `SELECT string_agg(a::text, ' ') FROM audit_log a WHERE action LIKE 'report.%'`)
	if !strings.Contains(entries, "report.received") || !strings.Contains(entries, "report.handled") {
		t.Errorf("entries: %s", entries)
	}
	for _, never := range []string{"who@example.com", "203.0.113", "They lied", "Asked them", f.App.ID.String()} {
		if strings.Contains(entries, never) {
			t.Errorf("the audit log has %q", never)
		}
	}
}

// Each address has its own limit, and no key names somebody else's address.
func TestReportLimitRealDB(t *testing.T) {
	f := api.New(t)
	owner, ownerToken := f.SignUp(t, "owner@example.com")
	f.GiveProject(t, owner)
	body := `{"website":"shop.example","reason":"scam"}`
	run := func(addr string, headers ...string) (accepted int) {
		for range 7 {
			if reportFrom(t, f, addr, body, headers...).Code == http.StatusNoContent {
				accepted++
			}
		}
		return accepted
	}
	if n := run("198.51.100.1"); n != 5 {
		t.Errorf("one address sent %d reports, want 5", n)
	}
	api.WantProblem(t, reportFrom(t, f, "198.51.100.1", body), http.StatusTooManyRequests, "rate-limited")
	if n := run("198.51.100.1", "X-Client-IP", "192.0.2.9", "X-Forwarded-For", "192.0.2.9"); n != 0 {
		t.Errorf("a header alone got %d more in", n)
	}
	if n := run("198.51.100.1", "X-Client-IP", "192.0.2.9", "X-Client-IP-Key", f.APIKey(t, ownerToken, f.App.ID)); n != 0 {
		t.Errorf("a project's key got %d more in", n)
	}
	if n := run("198.51.100.2"); n != 5 {
		t.Errorf("another address sent %d reports, want 5", n)
	}
}

func TestModerationRetentionRealDB(t *testing.T) {
	f := api.New(t)
	owner := f.Scalar(t, `SELECT owner_id::text FROM projects WHERE id = $1`, f.App.ID)
	f.Exec(`INSERT INTO project_reports (reason, contact_email, created_at) VALUES
		('scam', 'old@example.com', NOW() - INTERVAL '2 years 1 day'), ('scam', 'new@example.com', NOW() - INTERVAL '1 year 11 months')`)
	f.Exec(`INSERT INTO bans (kind, actor_id, reason, banned_by, banned_at, lifted_at) VALUES
		('user', gen_random_uuid(), 'stands', $1, NOW() - INTERVAL '20 years', NULL),
		('user', gen_random_uuid(), 'past', $1, NOW() - INTERVAL '20 years', NOW() - INTERVAL '5 years 1 day'),
		('user', gen_random_uuid(), 'recent', $1, NOW() - INTERVAL '20 years', NOW())`, owner)
	f.Exec(`INSERT INTO project_warnings (project_id, reason, warned_by, created_at) VALUES ($1, 'x', $2, NOW() - INTERVAL '6 years')`, f.App.ID, owner)
	gone := api.DecodeAs[models.Project](t, func() *httptest.ResponseRecorder {
		_, token := f.SignUp(t, "maker@example.com")
		return f.CreateProject(t, token, "gone", "")
	}(), http.StatusCreated)
	f.Exec(`WITH b AS (INSERT INTO bans (kind, project_id, actor_id, reason, banned_by) VALUES ('user', $1, gen_random_uuid(), 'deleted project', $2) RETURNING id)
		INSERT INTO ban_identities SELECT id, 'v1:x' FROM b`, gone.ID, owner)
	f.Exec(`UPDATE projects SET deleted_at = NOW() WHERE id = $1`, gone.ID)

	for _, job := range []string{"cleanup_moderation", "cleanup_reports"} {
		api.Must(t, job, f.RunJob(t, job))
	}
	left := f.Scalar(t, `SELECT concat_ws(' | ',
		(SELECT string_agg(contact_email, ' ') FROM project_reports),
		(SELECT string_agg(reason, ' ' ORDER BY reason) FROM bans),
		(SELECT COUNT(*) FROM project_warnings), (SELECT COUNT(*) FROM ban_identities))`)
	if left != "new@example.com | deleted project recent stands | 0 | 0" {
		t.Errorf("left: %s", left)
	}
}
