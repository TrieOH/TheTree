package app

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"IdentityX/internal/cachetags"
	"IdentityX/internal/domains"
	"IdentityX/internal/emails"
	"IdentityX/internal/jobs"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpcache"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

func (f *unifiedFixture) path(rest string) string {
	return "/projects/" + f.project.ID.String() + rest
}

// ownedProject gives the fixture's project to a person, and returns them with
// their session.
func (f *unifiedFixture) ownedProject(t *testing.T) (*models.Actor, string) {
	t.Helper()
	owner, token := f.signUp(t, "owner@example.com")
	f.giveProject(t, owner)
	return owner, token
}

// verify gives the fixture's project everything it needs, and lets it be
// noticed.
func (f *unifiedFixture) verify(t *testing.T) {
	t.Helper()
	for _, kind := range models.UserLegalDocuments {
		_, err := f.DB.InsertLegalDocument(t.Context(), sqlc.InsertLegalDocumentParams{
			Kind:        kind,
			ProjectID:   &f.project.ID,
			Major:       1,
			Change:      models.LegalMajor,
			Summary:     "First.",
			Content:     "Text",
			ContentHash: "hash",
			EffectiveAt: time.Now().AddDate(0, 0, 30),
		})
		mustNoErrApp(t, "publish", err)
	}
	f.Exec(`UPDATE projects SET domain = 'app.example.com', domain_token = 'tok', domain_verified_at = NOW(),
		support_email = 'help@app.example', support_email_confirmed_at = NOW(),
		data_protection_name = 'Ana', data_protection_email = 'privacy@app.example', agreement_migrated_at = NOW() WHERE id = $1`, f.project.ID)
	f.Exec(`INSERT INTO project_legal_identities (project_id, legal_name, tax_id_type, encrypted_tax_id) VALUES ($1, 'Ana', 'cpf', 'sealed')`, f.project.ID)
	f.verifications.Refresh(t.Context(), f.project.ID)
	f.verificationMail(t)
}

// fill brings the project to n people.
func (f *unifiedFixture) fill(t *testing.T, n int) {
	t.Helper()
	f.Exec(`INSERT INTO actors (project_id, auth_method, email, type, verified_at)
		SELECT $1, 'google', 'filler-' || uuidv7() || '@example.com', 'human', NOW()
		FROM generate_series(1, $2 - (SELECT COUNT(*) FROM actors WHERE project_id = $1 AND type = 'human'))`, f.project.ID, n)
}

func (f *unifiedFixture) tryRegister(t *testing.T, email string) *httptest.ResponseRecorder {
	t.Helper()
	return f.do(t, http.MethodPost, "/auth/register"+scopeQuery(&f.project.ID), "", `{"email":"`+email+`","password":"`+legalTestPassword+`"}`)
}

// verificationMail is the emails to owners queued since the last call.
func (f *unifiedFixture) verificationMail(t *testing.T) []emails.SendVerificationEmailArgs {
	t.Helper()
	f.jobs.mu.Lock()
	defer f.jobs.mu.Unlock()
	var out []emails.SendVerificationEmailArgs
	for _, job := range f.jobs.jobs {
		if m, ok := job.(emails.SendVerificationEmailArgs); ok {
			out = append(out, m)
		}
	}
	f.jobs.jobs = nil
	return out
}

func (f *unifiedFixture) wantNotice(t *testing.T, notice models.VerificationNotice, to string) emails.SendVerificationEmailArgs {
	t.Helper()
	sent := f.verificationMail(t)
	if len(sent) != 1 || sent[0].Notice != notice || sent[0].ToEmail != to {
		t.Fatalf("want %s to %s, got %+v", notice, to, sent)
	}
	return sent[0]
}

func (f *unifiedFixture) wantNoNotice(t *testing.T, when string) {
	t.Helper()
	if sent := f.verificationMail(t); len(sent) != 0 {
		t.Fatalf("%s: told %+v", when, sent)
	}
}

func (f *unifiedFixture) checklist(t *testing.T, token string) (models.ProjectVerification, []models.ProjectRequirement) {
	t.Helper()
	v := decodeAs[models.ProjectVerification](t, f.do(t, http.MethodGet, f.path("/verification"), token, ""), http.StatusOK)
	var missing []models.ProjectRequirement
	for _, r := range v.Requirements {
		if !r.Met {
			missing = append(missing, r.Requirement)
		}
	}
	if len(v.Requirements) != 7 || v.Verified != (len(missing) == 0) {
		t.Fatalf("checklist: %+v", v)
	}
	return v, missing
}

func (f *unifiedFixture) runDaily(t *testing.T) {
	t.Helper()
	mustNoErrApp(t, "daily", f.runJob(t, jobs.CheckVerifications))
}

func (f *unifiedFixture) inApp(t *testing.T, actorID uuid.UUID, kind string) int {
	t.Helper()
	list, err := f.DB.ListNotificationsForActor(t.Context(), sqlc.ListNotificationsForActorParams{ActorID: actorID, UnreadOnly: false, Kind: &kind, Lim: 100, Off: 0})
	mustNoErrApp(t, "notifications", err)
	return len(list)
}

func (f *unifiedFixture) days(n int) { f.now = func() time.Time { return time.Now().AddDate(0, 0, n) } }

// ── the limit ─────────────────────────────────────────────────────────────

func TestUserLimitCoversEveryWayInRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	owner, ownerToken := f.ownedProject(t)
	project := &f.project.ID
	f.register(t, "user@example.com", legalTestPassword, project)
	f.fill(t, 49)
	f.register(t, "last@example.com", legalTestPassword, project)
	f.verificationMail(t)

	create := func(body string) *httptest.ResponseRecorder {
		return f.do(t, http.MethodPost, f.path("/actors"), ownerToken, body)
	}
	human := `{"auth_method":"api_key","type":"human","email":"made@example.com"}`
	closed := func(when string) {
		t.Helper()
		f.provider.as("g-refused", "refused@example.com")
		for way, rec := range map[string]*httptest.ResponseRecorder{
			"password":             f.tryRegister(t, "new@example.com"),
			"a taken email":        f.tryRegister(t, "user@example.com"),
			"social":               f.oauthSignIn(t, project),
			"the project's server": create(human),
		} {
			if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "/sign-ups-closed") {
				t.Errorf("%s, %s: %d %s", when, way, rec.Code, rec.Body.String())
			}
			if strings.ContainsAny(strings.NewReplacer("403", "", f.project.ID.String(), "").Replace(rec.Body.String()), "0123456789") {
				t.Errorf("%s: the answer has a number in it: %s", way, rec.Body.String())
			}
		}
	}
	closed("full")
	if n := f.scalar(t, `SELECT COUNT(*)::text FROM actors WHERE project_id = $1 AND type = 'human'`, f.project.ID); n != "50" {
		t.Fatalf("%s people", n)
	}
	wantProblem(t, create(`{"auth_method":"api_key","type":"service","email":"bot@example.com"}`), http.StatusCreated, "service")

	// Whoever has an account signs in, with a new provider too, and the
	// platform and other projects go on.
	user := f.actorByEmail(t, "user@example.com", project)
	mustNoErrApp(t, "verify", f.DB.UpdateActorVerifiedAt(t.Context(), sqlc.UpdateActorVerifiedAtParams{ActorID: user.ID, VerifiedAt: new(time.Now())}))
	decodeTokens(t, f.login(t, "user@example.com", legalTestPassword, project), http.StatusOK)
	f.provider.as("g-user", "user@example.com")
	decodeTokens(t, f.oauthSignIn(t, project), http.StatusCreated)
	f.register(t, "elsewhere@example.com", legalTestPassword, nil)

	// A banned or deactivated account can come back, so it keeps its place.
	last := f.actorByEmail(t, "last@example.com", project)
	f.want(t, http.MethodPost, f.userBan(last.ID), ownerToken, banBody, http.StatusCreated, "")
	f.Exec(`UPDATE actors SET deactivated_at = NOW() WHERE id = $1`, user.ID)
	closed("with one banned and one deactivated")

	// A deleted one doesn't.
	f.Exec(`DELETE FROM actors WHERE id = $1`, last.ID)
	f.provider.as("g-new", "social@example.com")
	decodeTokens(t, f.oauthSignIn(t, project), http.StatusCreated)
	closed("full again")
	f.Exec(`DELETE FROM actors WHERE email = 'social@example.com'`)
	f.want(t, http.MethodPost, f.path("/actors"), ownerToken, human, http.StatusCreated, "made@example.com")
	closed("full once more")

	// Super admins' projects follow the same rule.
	_, err := f.DB.GivePlatformRole(t.Context(), sqlc.GivePlatformRoleParams{ActorID: owner.ID, Role: models.PlatformRoleSuperAdmin})
	mustNoErrApp(t, "role", err)
	closed("a super admin's")

	// The limit doesn't hold back a project that is closed for good reason.
	_, admin := f.platformAdmin(t, "admin@example.com", models.PlatformRoleAdmin)
	f.want(t, http.MethodPost, f.path("/ban"), admin, banBody, http.StatusCreated, "")
	wantProblem(t, f.tryRegister(t, "new@example.com"), http.StatusForbidden, "/project-banned")
}

// A banned email mustn't show as one in a full project.
func TestFullProjectAnswersABannedEmailTheSameRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	_, ownerToken := f.ownedProject(t)
	f.register(t, "bad@example.com", legalTestPassword, &f.project.ID)
	bad := f.actorByEmail(t, "bad@example.com", &f.project.ID)
	f.want(t, http.MethodPost, f.userBan(bad.ID), ownerToken, banBody, http.StatusCreated, "")
	f.Exec(`DELETE FROM actors WHERE id = $1`, bad.ID)
	wantProblem(t, f.tryRegister(t, "bad@example.com"), http.StatusConflict, "email-taken-for-scope")
	f.fill(t, 50)
	wantProblem(t, f.tryRegister(t, "bad@example.com"), http.StatusForbidden, "/sign-ups-closed")
}

func TestUserLimitHoldsWhenManySignUpAtOnceRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	owner, ownerToken := f.ownedProject(t)
	f.fill(t, 38)
	f.verificationMail(t)

	const each = 15
	var wg sync.WaitGroup
	codes := make(chan int, 3*each)
	for i := range each {
		wg.Go(func() { codes <- f.tryRegister(t, fmt.Sprintf("p%d@example.com", i)).Code })
		wg.Go(func() {
			codes <- f.do(t, http.MethodPost, f.path("/actors"), ownerToken, fmt.Sprintf(`{"auth_method":"api_key","type":"human","email":"s%d@example.com"}`, i)).Code
		})
		// What else writes the same rows at the same time.
		wg.Go(func() { f.verifications.Refresh(t.Context(), f.project.ID) })
		wg.Go(func() {
			f.do(t, http.MethodPatch, f.path(""), ownerToken, fmt.Sprintf(`{"support_email":"h%d@example.com"}`, i))
		})
	}
	wg.Wait()
	close(codes)
	got := map[int]int{}
	for code := range codes {
		got[code]++
	}
	if want := map[int]int{http.StatusCreated: 12, http.StatusForbidden: 2*each - 12}; !maps.Equal(got, want) {
		t.Errorf("answers %v, want %v", got, want)
	}
	if n := f.scalar(t, `SELECT COUNT(*)::text FROM actors WHERE project_id = $1 AND type = 'human'`, f.project.ID); n != "50" {
		t.Errorf("%s people", n)
	}
	if sent := f.verificationMail(t); len(sent) != 1 || f.inApp(t, owner.ID, models.NotificationUserLimit) != 1 {
		t.Errorf("warned with %d emails and %d notifications", len(sent), f.inApp(t, owner.ID, models.NotificationUserLimit))
	}
}

// Sign-ups to a verified project, or one in its grace, never wait for each
// other: neither takes the lock.
func TestExemptProjectsTakeNoLockRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	f.ownedProject(t)
	f.fill(t, 228)
	// register signs up while somebody else has the lock for 3 seconds.
	register := func(t *testing.T, email string) {
		t.Helper()
		tx, err := f.Pool.Begin(t.Context())
		mustNoErrApp(t, "begin", err)
		_, err = tx.Exec(t.Context(), `SELECT pg_advisory_xact_lock(hashtextextended('project_sign_ups:' || $1::uuid::text, 0))`, f.project.ID)
		mustNoErrApp(t, "lock", err)
		released := make(chan error, 1)
		time.AfterFunc(3*time.Second, func() { released <- tx.Rollback(context.Background()) })
		f.register(t, email, legalTestPassword, &f.project.ID)
		select {
		case err = <-released:
			t.Errorf("the sign-up waited for the lock (%v)", err)
		default:
			mustNoErrApp(t, "release", <-released)
		}
	}
	wantProblem(t, f.tryRegister(t, "early@example.com"), http.StatusForbidden, "/sign-ups-closed")

	f.Exec(`INSERT INTO project_verifications (project_id, grace_reason, grace_ends_at) VALUES ($1, 'existing_project', NOW() + INTERVAL '1 hour')
		ON CONFLICT (project_id) DO UPDATE SET grace_reason = EXCLUDED.grace_reason, grace_ends_at = EXCLUDED.grace_ends_at`, f.project.ID)
	t.Run("grace", func(t *testing.T) {
		register(t, "grace@example.com")
	})
	f.Exec(`UPDATE project_verifications SET grace_ends_at = NOW() - INTERVAL '1 second'`)
	wantProblem(t, f.tryRegister(t, "late@example.com"), http.StatusForbidden, "/sign-ups-closed")
	f.verify(t)
	t.Run("verified", func(t *testing.T) {
		register(t, "verified@example.com")
	})
	f.wantNoNotice(t, "a verified project")
}

func TestUserLimitWarningRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	// The fixture's project is an organization's: its owner hears of it, and
	// the admin who made it doesn't.
	owner := f.scalar(t, `SELECT o.owner_id::text FROM organizations o JOIN projects p ON p.organization_id = o.id WHERE p.id = $1`, f.project.ID)
	ownerID := uuid.MustParse(owner)
	email := f.scalar(t, `SELECT email FROM actors WHERE id = $1`, ownerID)
	f.Exec(`UPDATE projects SET owner_id = $1 WHERE id = $2`, f.newAccount(t, "maker@example.com"), f.project.ID)

	f.fill(t, 38)
	f.register(t, "n39@example.com", legalTestPassword, &f.project.ID)
	f.wantNoNotice(t, "at 39")
	f.register(t, "n40@example.com", legalTestPassword, &f.project.ID)
	sent := f.wantNotice(t, models.NoticeUserLimit, email)
	if sent.Users != 40 || sent.Project != f.project.Name || len(sent.Missing) != 7 || sent.GraceEndsAt != nil {
		t.Errorf("sent: %+v", sent)
	}
	f.register(t, "n41@example.com", legalTestPassword, &f.project.ID)
	f.runDaily(t)
	f.wantNoNotice(t, "after the warning")

	// Around the mark it's the same approach. Once it emptied, a new one.
	f.Exec(`DELETE FROM actors WHERE project_id = $1 AND email LIKE 'n4%'`, f.project.ID)
	f.register(t, "m40@example.com", legalTestPassword, &f.project.ID)
	f.wantNoNotice(t, "at 40 again")
	f.Exec(`DELETE FROM actors WHERE id IN (SELECT id FROM actors WHERE project_id = $1 LIMIT 10)`, f.project.ID)
	f.register(t, "k31@example.com", legalTestPassword, &f.project.ID)
	f.fill(t, 39)
	f.register(t, "k40@example.com", legalTestPassword, &f.project.ID)
	f.wantNotice(t, models.NoticeUserLimit, email)
	if n := f.inApp(t, ownerID, models.NotificationUserLimit); n != 2 {
		t.Errorf("%d notifications", n)
	}
}

func (f *unifiedFixture) newAccount(t *testing.T, email string) uuid.UUID {
	t.Helper()
	f.register(t, email, legalTestPassword, nil)
	return f.actorByEmail(t, email, nil).ID
}

// ── what a project needs ──────────────────────────────────────────────────

func TestEveryRequirementRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	owner, token := f.ownedProject(t)
	v, missing := f.checklist(t, token)
	if len(missing) != 7 || v.Users != 0 || v.UserLimit != 50 || !v.SignUpsOpen || v.Grace != nil {
		t.Fatalf("a new project: %+v", v)
	}
	f.verify(t)
	page := "/directory/projects/" + f.project.ID.String()
	_, missing = f.checklist(t, token)
	if len(missing) != 0 {
		t.Fatalf("missing %v", missing)
	}
	f.want(t, http.MethodGet, page, "", "", http.StatusOK, `"verified":true`)
	f.want(t, http.MethodGet, "/directory/projects", "", "", http.StatusOK, `"verified":true`)

	withdraw := `UPDATE legal_documents SET withdrawn_at = NOW() WHERE project_id = $1 AND kind = `
	for requirement, sql := range map[models.ProjectRequirement]string{
		models.RequiresVerifiedDomain:        `UPDATE projects SET domain_verified_at = NULL WHERE id = $1`,
		models.RequiresTerms:                 withdraw + `'terms'`,
		models.RequiresPrivacyPolicy:         withdraw + `'privacy_policy'`,
		models.RequiresLegalIdentity:         `DELETE FROM project_legal_identities WHERE project_id = $1`,
		models.RequiresSupportEmail:          `UPDATE projects SET support_email_confirmed_at = NULL WHERE id = $1`,
		models.RequiresDataProtectionContact: `UPDATE projects SET data_protection_name = NULL, data_protection_email = NULL WHERE id = $1`,
		models.RequiresAgreement:             `UPDATE projects SET agreement_migrated_at = NULL WHERE id = $1`,
	} {
		t.Run(string(requirement), func(t *testing.T) {
			tx, err := f.Pool.Begin(t.Context())
			mustNoErrApp(t, "begin", err)
			defer func() { _ = tx.Rollback(t.Context()) }()
			_, err = tx.Exec(t.Context(), sql, f.project.ID)
			mustNoErrApp(t, sql, err)
			// Read in the transaction, which nothing else sees.
			var verified, met bool
			err = tx.QueryRow(t.Context(), `SELECT EXISTS (SELECT 1 FROM verified_projects WHERE project_id = r.project_id), `+string(requirement)+`
				FROM project_requirements r WHERE project_id = $1`, f.project.ID).Scan(&verified, &met)
			mustNoErrApp(t, "read", err)
			var others int
			err = tx.QueryRow(t.Context(), `SELECT verified_domain::int + terms::int + privacy_policy::int + legal_identity::int + support_email::int
				+ data_protection_contact::int + agreement::int FROM project_requirements WHERE project_id = $1`, f.project.ID).Scan(&others)
			mustNoErrApp(t, "read others", err)
			if verified || met || others != 6 {
				t.Errorf("verified %v, met %v, with %d others", verified, met, others)
			}
		})
	}

	// The agreement counts as GET .../agreement shows it.
	agreement := func(state models.AgreementState, met bool) {
		t.Helper()
		f.want(t, http.MethodGet, f.path("/agreement"), token, "", http.StatusOK, `"state":"`+string(state)+`"`)
		_, missing := f.checklist(t, token)
		if slices.Contains(missing, models.RequiresAgreement) == met {
			t.Errorf("%s: missing %v", state, missing)
		}
	}
	agreement(models.AgreementMigrated, true)
	f.Exec(`UPDATE projects SET agreement_migrated_at = NULL WHERE id = $1`, f.project.ID)
	agreement(models.AgreementNotPublished, false)
	f.publishAgreement(t, 1, time.Now().AddDate(0, 0, 30))
	agreement(models.AgreementPending, false)
	f.want(t, http.MethodPost, "/legal-documents/project_agreement/acceptances", token, `{"version":"1.0"}`, http.StatusOK, "")
	agreement(models.AgreementAccepted, true)
	f.publishAgreement(t, 2, time.Now().Add(-time.Minute))
	agreement(models.AgreementOverdue, false)
	_, err := f.DB.GivePlatformRole(t.Context(), sqlc.GivePlatformRoleParams{ActorID: owner.ID, Role: models.PlatformRoleSuperAdmin})
	mustNoErrApp(t, "role", err)
	agreement(models.AgreementExempt, true)
}

func TestWhoSeesTheChecklistRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	_, owner := f.ownedProject(t)
	adminActor, admin := f.signUp(t, "admin@example.com")
	memberActor, member := f.signUp(t, "member@example.com")
	f.Exec(`INSERT INTO project_members (project_id, actor_id, role) VALUES ($1, $2, 'admin'), ($1, $3, 'member')`, f.project.ID, adminActor.ID, memberActor.ID)
	_, stranger := f.signUp(t, "stranger@example.com")
	_, platform := f.platformAdmin(t, "platform@example.com", models.PlatformRoleAdmin)
	f.register(t, "user@example.com", legalTestPassword, &f.project.ID)
	user := decodeTokens(t, f.login(t, "user@example.com", legalTestPassword, &f.project.ID), http.StatusOK).AccessToken

	for name, c := range map[string]struct {
		token  string
		status int
		want   string
	}{
		"owner":          {owner, http.StatusOK, `"requirement":"terms"`},
		"admin":          {admin, http.StatusOK, `"users":1`},
		"member":         {member, http.StatusForbidden, "insufficient-role"},
		"stranger":       {stranger, http.StatusForbidden, "insufficient-role"},
		"platform admin": {platform, http.StatusForbidden, "insufficient-role"},
		"a user of it":   {user, http.StatusUnauthorized, "platform-only"},
		"nobody":         {"", http.StatusUnauthorized, "unauthenticated"},
	} {
		rec := f.do(t, http.MethodGet, f.path("/verification"), c.token, "")
		if rec.Code != c.status || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	for _, c := range []struct{ method, path, body string }{
		{http.MethodPut, "/data-protection-contact", `{"name":"A","email":"a@example.com"}`},
		{http.MethodDelete, "/data-protection-contact", ""},
		{http.MethodPost, "/support-email:send-confirmation", ""},
	} {
		f.want(t, c.method, f.path(c.path), member, c.body, http.StatusForbidden, "insufficient-role")
	}
}

// ── graces ────────────────────────────────────────────────────────────────

func TestLosingVerificationRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	owner, token := f.ownedProject(t)
	f.fill(t, 60)
	f.verify(t)
	f.runDaily(t)
	f.wantNoNotice(t, "a verified project")
	if got := f.auditLog(t, f.path("/audit-log?action=project.verified"), token).Items; len(got) != 1 || got[0].ActorKind != models.AuditActorSystem {
		t.Errorf("audit: %+v", got)
	}

	// Through the API, so that it's told right away.
	f.want(t, http.MethodDelete, f.path("/data-protection-contact"), token, "", http.StatusNoContent, "")
	sent := f.wantNotice(t, models.NoticeVerificationLost, "owner@example.com")
	if sent.GraceEndsAt == nil || time.Until(*sent.GraceEndsAt).Round(time.Hour) != 30*24*time.Hour ||
		!slices.Equal(sent.Missing, []models.ProjectRequirement{models.RequiresDataProtectionContact}) {
		t.Errorf("sent: %+v", sent)
	}
	v, _ := f.checklist(t, token)
	if v.Verified || v.Grace == nil || v.Grace.Reason != models.GraceRequirementLost || !v.SignUpsOpen {
		t.Errorf("checklist: %+v", v)
	}
	// A grace is only for the limit.
	f.want(t, http.MethodGet, "/directory/projects/"+f.project.ID.String(), "", "", http.StatusOK, `"verified":false`)
	f.register(t, "ingrace@example.com", legalTestPassword, &f.project.ID)
	lost := f.auditLog(t, f.path("/audit-log?action=project.verification_lost"), token).Items
	if len(lost) != 1 || !strings.Contains(string(*lost[0].After), `"missing":"data_protection_contact"`) {
		t.Errorf("audit: %+v", lost)
	}

	// Losing more changes nothing about it.
	f.want(t, http.MethodDelete, f.path("/domain"), token, "", http.StatusNoContent, "")
	f.runDaily(t)
	f.wantNoNotice(t, "a second requirement")

	f.days(26)
	f.runDaily(t)
	f.runDaily(t)
	f.wantNotice(t, models.NoticeGraceEnding, "owner@example.com")

	f.days(31)
	f.Exec(`UPDATE project_verifications SET grace_ends_at = NOW() - INTERVAL '1 day'`)
	f.runDaily(t)
	if sent := f.wantNotice(t, models.NoticeUserLimit, "owner@example.com"); sent.Users != 50 {
		t.Errorf("sent: %+v", sent)
	}
	wantProblem(t, f.tryRegister(t, "late@example.com"), http.StatusForbidden, "/sign-ups-closed")
	v, _ = f.checklist(t, token)
	if v.Grace != nil || v.SignUpsOpen || v.Users != 61 {
		t.Errorf("checklist: %+v", v)
	}
	for _, kind := range []string{models.NotificationVerificationLost, models.NotificationVerificationGraceEnding, models.NotificationUserLimit} {
		if n := f.inApp(t, owner.ID, kind); n != 1 {
			t.Errorf("%d of %s", n, kind)
		}
	}
}

// What was lost counts as verified until it's noticed, so nobody is refused
// in between.
func TestLossNobodyNoticedYetRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	f.ownedProject(t)
	f.fill(t, 60)
	f.verify(t)
	f.Exec(`UPDATE projects SET domain_verified_at = NULL WHERE id = $1`, f.project.ID)
	f.register(t, "between@example.com", legalTestPassword, &f.project.ID)
	f.runDaily(t)
	f.wantNotice(t, models.NoticeVerificationLost, "owner@example.com")
	f.register(t, "after@example.com", legalTestPassword, &f.project.ID)
}

// A project that existed keeps taking people for its 60 days, whatever it
// has, and its owner is told at the first run.
func TestExistingProjectRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	owner, token := f.ownedProject(t)
	f.fill(t, 228)
	f.Exec(`INSERT INTO project_verifications (project_id, grace_reason, grace_ends_at) VALUES ($1, 'existing_project', NOW() + INTERVAL '60 days')`, f.project.ID)
	f.runDaily(t)
	f.runDaily(t)
	f.wantNotice(t, models.NoticeGraceStarted, "owner@example.com")
	if f.inApp(t, owner.ID, models.NotificationVerificationGrace) != 1 {
		t.Error("no notification")
	}
	f.register(t, "n229@example.com", legalTestPassword, &f.project.ID)
	f.wantNoNotice(t, "in the grace")
	v, _ := f.checklist(t, token)
	if v.Users != 229 || !v.SignUpsOpen || v.Grace == nil || v.Grace.Reason != models.GraceExistingProject {
		t.Errorf("checklist: %+v", v)
	}
	// One made now gets none.
	made := decodeAs[models.Project](t, f.createProject(t, token, "brandnew", ""), http.StatusCreated)
	f.runDaily(t)
	f.want(t, http.MethodGet, "/projects/"+made.ID.String()+"/verification", token, "", http.StatusOK, `"grace":null`)
}

// A failing domain has 7 days of its own. They are part of the 30.
func TestDomainGraceIsNotStackedRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	_, token := f.ownedProject(t)
	f.verify(t)
	failedAt := time.Now().Add(-8 * 24 * time.Hour)
	f.Exec(`UPDATE projects SET domain_check_failed_at = $1 WHERE id = $2`, failedAt, f.project.ID)
	f.Exec(`UPDATE project_verifications SET verified_since = NOW() - INTERVAL '100 days'`)

	ctrl := mock.NewMockController(t)
	dns := mock.Mock[domains.Resolver](ctrl)
	mock.When(dns.LookupTXT(mock.AnyContext(), mock.AnyString())).ThenReturn(nil, nil)
	worker := jobs.Registry(jobs.Deps{DB: f.DB, Tx: f.Tx, Audit: f.Audit, DNS: dns, Jobs: f.jobs, Verification: f.verifications})
	mustNoErrApp(t, "recheck", worker.Dispatch(t.Context(), libjobs.Envelope{Kind: jobs.RecheckDomains}))
	f.wantNotice(t, models.NoticeVerificationLost, "owner@example.com")
	v, missing := f.checklist(t, token)
	if v.Grace == nil || v.Grace.EndsAt.Sub(failedAt).Round(time.Minute) != models.LapseGrace || !slices.Equal(missing, []models.ProjectRequirement{models.RequiresVerifiedDomain}) {
		t.Errorf("grace %+v, missing %v", v.Grace, missing)
	}
}

// Another owner starts without the last one's identity and agreement.
func TestTransferLosesVerificationRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	_, token := f.ownedProject(t)
	next, _ := f.signUp(t, "next@example.com")
	f.verify(t)
	f.want(t, http.MethodPost, f.path(":transfer"), token, `{"target_actor_id":"`+next.ID.String()+`"}`, http.StatusOK, "")
	sent := f.wantNotice(t, models.NoticeVerificationLost, "next@example.com")
	if !slices.Equal(sent.Missing, []models.ProjectRequirement{models.RequiresLegalIdentity, models.RequiresAgreement}) {
		t.Errorf("missing: %v", sent.Missing)
	}
}

// A project closed by a ban is left alone until it's open again.
func TestBannedProjectIsNotToldRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	_, token := f.ownedProject(t)
	f.verify(t)
	_, admin := f.platformAdmin(t, "admin@example.com", models.PlatformRoleAdmin)
	f.want(t, http.MethodPost, f.path("/ban"), admin, banBody, http.StatusCreated, "")
	f.want(t, http.MethodDelete, f.path("/domain"), token, "", http.StatusNoContent, "")
	f.runDaily(t)
	f.wantNoNotice(t, "banned")
	f.want(t, http.MethodDelete, f.path("/ban"), admin, "", http.StatusNoContent, "")
	f.runDaily(t)
	f.wantNotice(t, models.NoticeVerificationLost, "owner@example.com")
}

// Publishing through the API makes the project verified at once, before the
// documents take effect, and withdrawing one undoes it. Both purge the
// directory.
func TestPublishingVerifiesRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	_, token := f.ownedProject(t)
	f.verify(t)
	cached := httpcache.Middleware(f.router)
	purges := func(method, path, body string, status int) bool {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		cached.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
		}
		return strings.Contains(rec.Header().Get(httpcache.PurgeHeader), cachetags.Directory)
	}
	docs := f.path("/legal-documents/terms")
	if !purges(http.MethodPost, docs+"/versions/1.0:withdraw", "", http.StatusOK) {
		t.Error("the directory keeps saying it's verified")
	}
	f.wantNotice(t, models.NoticeVerificationLost, "owner@example.com")
	if !purges(http.MethodPost, docs+"/versions", `{"change":"major","summary":"Again.","content":"Other text","affected_users":0}`, http.StatusOK) {
		t.Error("the directory doesn't learn that it's verified")
	}
	f.want(t, http.MethodGet, "/directory/projects/"+f.project.ID.String(), "", "", http.StatusOK, `"verified":true`)
	if purges(http.MethodPost, docs+"/versions", `{"change":"revision","summary":"Typo.","content":"Better text"}`, http.StatusOK) {
		t.Error("nothing changed for the directory")
	}
}

// ── the two contacts ──────────────────────────────────────────────────────

// confirmationToken is the token of the last link sent, "" for none.
func (f *unifiedFixture) confirmationToken(t *testing.T, to string) string {
	t.Helper()
	f.jobs.mu.Lock()
	defer f.jobs.mu.Unlock()
	token := ""
	for _, job := range f.jobs.jobs {
		if m, ok := job.(emails.SendSupportEmailConfirmationArgs); ok {
			if m.ToEmail != to || m.BaseURL != "https://idx.test" || m.ExpiryHours != 48 {
				t.Fatalf("sent %+v", m)
			}
			token = m.Token
		}
	}
	f.jobs.jobs = nil
	return token
}

func TestSupportEmailConfirmationRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	_, token := f.ownedProject(t)
	send := func(to string) string {
		t.Helper()
		f.want(t, http.MethodPost, f.path("/support-email:send-confirmation"), token, "", http.StatusNoContent, "")
		return f.confirmationToken(t, to)
	}
	setEmail := func(email string) {
		t.Helper()
		f.want(t, http.MethodPatch, f.path(""), token, `{"support_email":"`+email+`"}`, http.StatusOK, email)
	}
	confirm := func(link string, status int, want string) {
		t.Helper()
		f.want(t, http.MethodPost, "/support-email:confirm", "", `{"token":"`+link+`"}`, status, want)
	}
	confirmed := func(want bool) {
		t.Helper()
		rec := f.want(t, http.MethodGet, f.path(""), token, "", http.StatusOK, "support_email_confirmed_at")
		if strings.Contains(rec.Body.String(), `"support_email_confirmed_at":null`) == want {
			t.Fatalf("confirmed: want %v, got %s", want, rec.Body.String())
		}
	}

	f.want(t, http.MethodPost, f.path("/support-email:send-confirmation"), token, "", http.StatusConflict, "support-email-not-set")
	confirm("nonsense", http.StatusBadRequest, "action-token-invalid")

	setEmail("a@example.com")
	confirmed(false)
	linkA := send("a@example.com")

	// Another address meanwhile: the link proves nothing about it.
	setEmail("b@example.com")
	confirm(linkA, http.StatusBadRequest, "action-token-invalid")
	confirmed(false)

	linkB := send("b@example.com")
	confirm(linkB, http.StatusNoContent, "")
	confirmed(true)
	confirm(linkB, http.StatusNoContent, "") // clicked twice
	if again := send("b@example.com"); again != "" {
		t.Error("a confirmed address got another link")
	}

	// What doesn't change the address keeps the confirmation.
	f.want(t, http.MethodPatch, f.path(""), token, `{"description":"New."}`, http.StatusOK, "New.")
	setEmail("b@example.com")
	confirmed(true)
	setEmail("c@example.com")
	confirmed(false)
	confirm(linkB, http.StatusBadRequest, "action-token-used")
	setEmail("b@example.com")
	confirm(linkB, http.StatusBadRequest, "action-token-used")
	confirmed(false)

	expired := send("b@example.com")
	f.Exec(`UPDATE action_tokens SET expires_at = NOW() - INTERVAL '1 second' WHERE used_at IS NULL`)
	confirm(expired, http.StatusBadRequest, "action-token-expired")
	confirmed(false)

	// A link for something else isn't one for this, nor the other way around.
	f.want(t, http.MethodPost, "/auth/verify-email", "", `{"token":"`+expired+`"}`, http.StatusBadRequest, "action-token-invalid")

	f.want(t, http.MethodPost, f.path("/support-email:send-confirmation"), token, "", http.StatusTooManyRequests, "rate-limited")

	seen := f.auditLog(t, f.path("/audit-log?action=project.support_email_confirmed"), token).Items
	if len(seen) != 1 || seen[0].ActorID != nil || seen[0].After != nil {
		t.Errorf("audit: %+v", seen)
	}
}

func TestDataProtectionContactRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	_, token := f.ownedProject(t)
	contact := f.path("/data-protection-contact")
	policy := f.path("/legal-documents/privacy_policy")
	for _, bad := range []string{
		`{"name":" ","email":"privacy@example.com"}`, `{"name":"Ana","email":"Ana <privacy@example.com>"}`, `{"name":"Ana","email":""}`,
		`{"name":"` + strings.Repeat("é", 201) + `","email":"privacy@example.com"}`, `{"name":"Ana"}`,
	} {
		f.want(t, http.MethodPut, contact, token, bad, http.StatusBadRequest, "")
	}
	f.want(t, http.MethodPut, contact, token, `{"name":" Ana  Example ","email":" privacy@example.com "}`, http.StatusOK,
		`"data_protection_contact":{"name":"Ana Example","email":"privacy@example.com"}`)

	// Public with the privacy policy, and nowhere else.
	f.want(t, http.MethodGet, policy, "", "", http.StatusNotFound, "not-found")
	for _, kind := range []models.LegalDocumentKind{models.LegalTerms, models.LegalPrivacyPolicy} {
		_, err := f.DB.InsertLegalDocument(t.Context(), sqlc.InsertLegalDocumentParams{
			Kind:        kind,
			ProjectID:   &f.project.ID,
			Major:       1,
			Change:      models.LegalMajor,
			Summary:     "First.",
			Content:     "Text",
			ContentHash: "hash",
			EffectiveAt: time.Now().AddDate(0, 0, 30),
		})
		mustNoErrApp(t, "publish", err)
	}
	f.want(t, http.MethodGet, policy, "", "", http.StatusOK, "privacy@example.com")
	f.want(t, http.MethodGet, policy+"/versions/1.0", "", "", http.StatusOK, "Ana Example")
	for _, elsewhere := range []string{f.path("/legal-documents/terms"), policy + "/versions", "/directory/projects/" + f.project.ID.String()} {
		if rec := f.want(t, http.MethodGet, elsewhere, "", "", http.StatusOK, ""); strings.Contains(rec.Body.String(), "privacy@example.com") {
			t.Errorf("%s shows the contact", elsewhere)
		}
	}
	if kept := f.scalar(t, `SELECT COALESCE(string_agg(a::text, ' '), '') FROM audit_log a`); strings.Contains(kept, "privacy@example.com") || strings.Contains(kept, "Ana Example") {
		t.Error("the audit log has the contact")
	}

	f.want(t, http.MethodDelete, f.path(""), token, "", http.StatusNoContent, "")
	if rec := f.want(t, http.MethodGet, policy, "", "", http.StatusOK, "Text"); strings.Contains(rec.Body.String(), "privacy@example.com") {
		t.Error("a deleted project's contact is still public")
	}
	if n := f.scalar(t, `SELECT COUNT(*)::text FROM projects WHERE data_protection_name IS NOT NULL OR data_protection_email IS NOT NULL`); n != "0" {
		t.Error("the contact outlives the project")
	}
}
