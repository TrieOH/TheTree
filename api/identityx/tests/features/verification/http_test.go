package verification_test

import (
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

	"IdentityX/gen/cachetags"
	"IdentityX/gen/db"
	"IdentityX/internal/testsetup/api"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/backend/backendtest"
	"github.com/TrieOH/ts/kit/httpcache"
)

// ownedProject gives the fixture's project to a person, and returns them with
// their session.
func ownedProject(t *testing.T, f *api.API) (*models.Actor, string) {
	t.Helper()
	owner, token := f.SignUp(t, "owner@example.com")
	f.GiveProject(t, owner)
	return owner, token
}

// verify gives the fixture's project everything it needs, and lets it be
// noticed.
func verify(t *testing.T, f *api.API) {
	t.Helper()
	for _, kind := range models.UserLegalDocuments {
		_, err := f.DB.InsertLegalDocument(t.Context(), db.InsertLegalDocumentParams{
			Kind:        kind,
			ProjectID:   &f.App.ID,
			Major:       1,
			Change:      models.LegalMajor,
			Summary:     "First.",
			Content:     "Text",
			ContentHash: "hash",
			EffectiveAt: time.Now().AddDate(0, 0, 30),
		})
		api.Must(t, "publish", err)
	}
	f.Exec(`UPDATE projects SET domain = 'app.example.com', domain_token = 'tok', domain_verified_at = NOW(),
		support_email = 'help@app.example', support_email_confirmed_at = NOW(),
		data_protection_name = 'Ana', data_protection_email = 'privacy@app.example', agreement_migrated_at = NOW() WHERE id = $1`, f.App.ID)
	f.Exec(`INSERT INTO project_legal_identities (project_id, legal_name, tax_id_type, encrypted_tax_id) VALUES ($1, 'Ana', 'cpf', 'sealed')`, f.App.ID)
	f.Verification.Refresh(t.Context(), f.App.ID)
	verificationMail(t, f)
}

// fill brings the project to n people.
func fill(t *testing.T, f *api.API, n int) {
	t.Helper()
	f.Exec(`INSERT INTO actors (project_id, auth_method, email, type, verified_at)
		SELECT $1, 'google', 'filler-' || uuidv7() || '@example.com', 'human', NOW()
		FROM generate_series(1, $2 - (SELECT COUNT(*) FROM actors WHERE project_id = $1 AND type = 'human'))`, f.App.ID, n)
}

func tryRegister(t *testing.T, f *api.API, email string) *httptest.ResponseRecorder {
	t.Helper()
	return f.Do(t, http.MethodPost, "/auth/register"+api.ScopeQuery(&f.App.ID), "", `{"email":"`+email+`","password":"`+api.Password+`"}`)
}

// verificationMail is the emails to owners queued since the last call.
func verificationMail(t *testing.T, f *api.API) []models.VerificationEmail {
	t.Helper()
	return backendtest.Args[models.VerificationEmail](t, f.Jobs.Take(), "verification_email.send")
}

func wantNotice(t *testing.T, f *api.API, notice models.VerificationNotice, to string) models.VerificationEmail {
	t.Helper()
	sent := verificationMail(t, f)
	if len(sent) != 1 || sent[0].Notice != notice || sent[0].ToEmail != to {
		t.Fatalf("want %s to %s, got %+v", notice, to, sent)
	}
	return sent[0]
}

func wantNoNotice(t *testing.T, f *api.API, when string) {
	t.Helper()
	if sent := verificationMail(t, f); len(sent) != 0 {
		t.Fatalf("%s: told %+v", when, sent)
	}
}

func checklist(t *testing.T, f *api.API, token string) (models.ProjectVerification, []models.ProjectRequirement) {
	t.Helper()
	v := api.DecodeAs[models.ProjectVerification](t, f.Do(t, http.MethodGet, f.Path("/verification"), token, ""), http.StatusOK)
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

func runDaily(t *testing.T, f *api.API) {
	t.Helper()
	api.Must(t, "daily", f.RunJob(t, "verifications.check"))
}

func inApp(t *testing.T, f *api.API, actorID uuid.UUID, kind string) int {
	t.Helper()
	list, err := f.DB.ListNotificationsForActor(t.Context(), db.ListNotificationsForActorParams{ActorID: actorID, UnreadOnly: false, Kind: &kind, Lim: 100, Off: 0})
	api.Must(t, "notifications", err)
	return len(list)
}

func days(f *api.API, n int) { f.Now = func() time.Time { return time.Now().AddDate(0, 0, n) } }

// ── the limit ─────────────────────────────────────────────────────────────

func TestUserLimitCoversEveryWayInRealDB(t *testing.T) {
	f := api.New(t)
	owner, ownerToken := ownedProject(t, f)
	project := &f.App.ID
	f.Register(t, "user@example.com", api.Password, project)
	fill(t, f, 49)
	f.Register(t, "last@example.com", api.Password, project)
	verificationMail(t, f)

	create := func(body string) *httptest.ResponseRecorder {
		return f.Do(t, http.MethodPost, f.Path("/actors"), ownerToken, body)
	}
	human := `{"auth_method":"api_key","type":"human","email":"made@example.com"}`
	closed := func(when string) {
		t.Helper()
		f.Provider.As("g-refused", "refused@example.com")
		for way, rec := range map[string]*httptest.ResponseRecorder{
			"password":             tryRegister(t, f, "new@example.com"),
			"a taken email":        tryRegister(t, f, "user@example.com"),
			"social":               f.OauthSignIn(t, project),
			"the project's server": create(human),
		} {
			if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "/sign-ups-closed") {
				t.Errorf("%s, %s: %d %s", when, way, rec.Code, rec.Body.String())
			}
			if strings.ContainsAny(strings.NewReplacer("403", "", f.App.ID.String(), "").Replace(rec.Body.String()), "0123456789") {
				t.Errorf("%s: the answer has a number in it: %s", way, rec.Body.String())
			}
		}
	}
	closed("full")
	if n := f.Scalar(t, `SELECT COUNT(*)::text FROM actors WHERE project_id = $1 AND type = 'human'`, f.App.ID); n != "50" {
		t.Fatalf("%s people", n)
	}
	api.WantProblem(t, create(`{"auth_method":"api_key","type":"service","email":"bot@example.com"}`), http.StatusCreated, "service")

	// Whoever has an account signs in, with a new provider too, and the
	// platform and other projects go on.
	user := f.ActorByEmail(t, "user@example.com", project)
	api.Must(t, "verify", f.DB.UpdateActorVerifiedAt(t.Context(), db.UpdateActorVerifiedAtParams{ActorID: user.ID, VerifiedAt: new(time.Now())}))
	api.DecodeTokens(t, f.Login(t, "user@example.com", api.Password, project), http.StatusOK)
	f.Provider.As("g-user", "user@example.com")
	api.DecodeTokens(t, f.OauthSignIn(t, project), http.StatusCreated)
	f.Register(t, "elsewhere@example.com", api.Password, nil)

	// A banned or deactivated account can come back, so it keeps its place.
	last := f.ActorByEmail(t, "last@example.com", project)
	f.Want(t, http.MethodPost, f.UserBan(last.ID), ownerToken, api.BanBody, http.StatusCreated, "")
	f.Exec(`UPDATE actors SET deactivated_at = NOW() WHERE id = $1`, user.ID)
	closed("with one banned and one deactivated")

	// A deleted one doesn't.
	f.Exec(`DELETE FROM actors WHERE id = $1`, last.ID)
	f.Provider.As("g-new", "social@example.com")
	api.DecodeTokens(t, f.OauthSignIn(t, project), http.StatusCreated)
	closed("full again")
	f.Exec(`DELETE FROM actors WHERE email = 'social@example.com'`)
	f.Want(t, http.MethodPost, f.Path("/actors"), ownerToken, human, http.StatusCreated, "made@example.com")
	closed("full once more")

	// Super admins' projects follow the same rule.
	_, err := f.DB.GivePlatformRole(t.Context(), db.GivePlatformRoleParams{ActorID: owner.ID, Role: models.PlatformRoleSuperAdmin})
	api.Must(t, "role", err)
	closed("a super admin's")

	// The limit doesn't hold back a project that is closed for good reason.
	_, admin := f.PlatformAdmin(t, "admin@example.com", models.PlatformRoleAdmin)
	f.Want(t, http.MethodPost, f.Path("/ban"), admin, api.BanBody, http.StatusCreated, "")
	api.WantProblem(t, tryRegister(t, f, "new@example.com"), http.StatusForbidden, "/project-banned")
}

func TestUserLimitHoldsWhenManySignUpAtOnceRealDB(t *testing.T) {
	f := api.New(t)
	owner, ownerToken := ownedProject(t, f)
	fill(t, f, 38)
	verificationMail(t, f)

	const each = 15
	var wg sync.WaitGroup
	codes := make(chan int, 3*each)
	for i := range each {
		wg.Go(func() { codes <- tryRegister(t, f, fmt.Sprintf("p%d@example.com", i)).Code })
		wg.Go(func() {
			codes <- f.Do(t, http.MethodPost, f.Path("/actors"), ownerToken, fmt.Sprintf(`{"auth_method":"api_key","type":"human","email":"s%d@example.com"}`, i)).Code
		})
		// What else writes the same rows at the same time.
		wg.Go(func() { f.Verification.Refresh(t.Context(), f.App.ID) })
		wg.Go(func() {
			f.Do(t, http.MethodPatch, f.Path(""), ownerToken, fmt.Sprintf(`{"support_email":"h%d@example.com"}`, i))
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
	if n := f.Scalar(t, `SELECT COUNT(*)::text FROM actors WHERE project_id = $1 AND type = 'human'`, f.App.ID); n != "50" {
		t.Errorf("%s people", n)
	}
	if sent := verificationMail(t, f); len(sent) != 1 || inApp(t, f, owner.ID, models.NotificationUserLimit) != 1 {
		t.Errorf("warned with %d emails and %d notifications", len(sent), inApp(t, f, owner.ID, models.NotificationUserLimit))
	}
}

// ── what a project needs ──────────────────────────────────────────────────

func TestEveryRequirementRealDB(t *testing.T) {
	f := api.New(t)
	owner, token := ownedProject(t, f)
	v, missing := checklist(t, f, token)
	if len(missing) != 7 || v.Users != 0 || v.UserLimit != 50 || !v.SignUpsOpen || v.Grace != nil {
		t.Fatalf("a new project: %+v", v)
	}
	verify(t, f)
	page := "/directory/projects/" + f.App.ID.String()
	_, missing = checklist(t, f, token)
	if len(missing) != 0 {
		t.Fatalf("missing %v", missing)
	}
	f.Want(t, http.MethodGet, page, "", "", http.StatusOK, `"verified":true`)
	f.Want(t, http.MethodGet, "/directory/projects", "", "", http.StatusOK, `"verified":true`)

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
			api.Must(t, "begin", err)
			defer func() { _ = tx.Rollback(t.Context()) }()
			_, err = tx.Exec(t.Context(), sql, f.App.ID)
			api.Must(t, sql, err)
			// Read in the transaction, which nothing else sees.
			var verified, met bool
			err = tx.QueryRow(t.Context(), `SELECT EXISTS (SELECT 1 FROM verified_projects WHERE project_id = r.project_id), `+string(requirement)+`
				FROM project_requirements r WHERE project_id = $1`, f.App.ID).Scan(&verified, &met)
			api.Must(t, "read", err)
			var others int
			err = tx.QueryRow(t.Context(), `SELECT verified_domain::int + terms::int + privacy_policy::int + legal_identity::int + support_email::int
				+ data_protection_contact::int + agreement::int FROM project_requirements WHERE project_id = $1`, f.App.ID).Scan(&others)
			api.Must(t, "read others", err)
			if verified || met || others != 6 {
				t.Errorf("verified %v, met %v, with %d others", verified, met, others)
			}
		})
	}

	// The agreement counts as GET .../agreement shows it.
	agreement := func(state models.AgreementState, met bool) {
		t.Helper()
		f.Want(t, http.MethodGet, f.Path("/agreement"), token, "", http.StatusOK, `"state":"`+string(state)+`"`)
		_, missing := checklist(t, f, token)
		if slices.Contains(missing, models.RequiresAgreement) == met {
			t.Errorf("%s: missing %v", state, missing)
		}
	}
	agreement(models.AgreementMigrated, true)
	f.Exec(`UPDATE projects SET agreement_migrated_at = NULL WHERE id = $1`, f.App.ID)
	agreement(models.AgreementNotPublished, false)
	f.PublishAgreement(t, 1, time.Now().AddDate(0, 0, 30))
	agreement(models.AgreementPending, false)
	f.Want(t, http.MethodPost, "/legal-documents/project_agreement/acceptances", token, `{"version":"1.0"}`, http.StatusOK, "")
	agreement(models.AgreementAccepted, true)
	f.PublishAgreement(t, 2, time.Now().Add(-time.Minute))
	agreement(models.AgreementOverdue, false)
	_, err := f.DB.GivePlatformRole(t.Context(), db.GivePlatformRoleParams{ActorID: owner.ID, Role: models.PlatformRoleSuperAdmin})
	api.Must(t, "role", err)
	agreement(models.AgreementExempt, true)
}

func TestWhoSeesTheChecklistRealDB(t *testing.T) {
	f := api.New(t)
	_, owner := ownedProject(t, f)
	adminActor, admin := f.SignUp(t, "admin@example.com")
	memberActor, member := f.SignUp(t, "member@example.com")
	f.Exec(`INSERT INTO project_members (project_id, actor_id, role) VALUES ($1, $2, 'admin'), ($1, $3, 'member')`, f.App.ID, adminActor.ID, memberActor.ID)
	_, stranger := f.SignUp(t, "stranger@example.com")
	_, platform := f.PlatformAdmin(t, "platform@example.com", models.PlatformRoleAdmin)
	f.Register(t, "user@example.com", api.Password, &f.App.ID)
	user := api.DecodeTokens(t, f.Login(t, "user@example.com", api.Password, &f.App.ID), http.StatusOK).AccessToken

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
		rec := f.Do(t, http.MethodGet, f.Path("/verification"), c.token, "")
		if rec.Code != c.status || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	for _, c := range []struct{ method, path, body string }{
		{http.MethodPut, "/data-protection-contact", `{"name":"A","email":"a@example.com"}`},
		{http.MethodDelete, "/data-protection-contact", ""},
		{http.MethodPost, "/support-email:send-confirmation", ""},
	} {
		f.Want(t, c.method, f.Path(c.path), member, c.body, http.StatusForbidden, "insufficient-role")
	}
}

// ── graces ────────────────────────────────────────────────────────────────

func TestLosingVerificationRealDB(t *testing.T) {
	f := api.New(t)
	owner, token := ownedProject(t, f)
	fill(t, f, 60)
	verify(t, f)
	runDaily(t, f)
	wantNoNotice(t, f, "a verified project")
	if got := f.AuditLog(t, f.Path("/audit-log?action=project.verified"), token).Items; len(got) != 1 || got[0].ActorKind != models.AuditActorSystem {
		t.Errorf("audit: %+v", got)
	}

	// Through the API, so that it's told right away.
	f.Want(t, http.MethodDelete, f.Path("/data-protection-contact"), token, "", http.StatusNoContent, "")
	sent := wantNotice(t, f, models.NoticeVerificationLost, "owner@example.com")
	if sent.GraceEndsAt == nil || time.Until(*sent.GraceEndsAt).Round(time.Hour) != 30*24*time.Hour ||
		!slices.Equal(sent.Missing, []models.ProjectRequirement{models.RequiresDataProtectionContact}) {
		t.Errorf("sent: %+v", sent)
	}
	v, _ := checklist(t, f, token)
	if v.Verified || v.Grace == nil || v.Grace.Reason != models.GraceRequirementLost || !v.SignUpsOpen {
		t.Errorf("checklist: %+v", v)
	}
	// A grace is only for the limit.
	f.Want(t, http.MethodGet, "/directory/projects/"+f.App.ID.String(), "", "", http.StatusOK, `"verified":false`)
	f.Register(t, "ingrace@example.com", api.Password, &f.App.ID)
	lost := f.AuditLog(t, f.Path("/audit-log?action=project.verification_lost"), token).Items
	if len(lost) != 1 || !strings.Contains(string(*lost[0].After), `"missing":"data_protection_contact"`) {
		t.Errorf("audit: %+v", lost)
	}

	// Losing more changes nothing about it.
	f.Want(t, http.MethodDelete, f.Path("/domain"), token, "", http.StatusNoContent, "")
	runDaily(t, f)
	wantNoNotice(t, f, "a second requirement")

	days(f, 26)
	runDaily(t, f)
	runDaily(t, f)
	wantNotice(t, f, models.NoticeGraceEnding, "owner@example.com")

	days(f, 31)
	f.Exec(`UPDATE project_verifications SET grace_ends_at = NOW() - INTERVAL '1 day'`)
	runDaily(t, f)
	if sent := wantNotice(t, f, models.NoticeUserLimit, "owner@example.com"); sent.Users != 50 {
		t.Errorf("sent: %+v", sent)
	}
	api.WantProblem(t, tryRegister(t, f, "late@example.com"), http.StatusForbidden, "/sign-ups-closed")
	v, _ = checklist(t, f, token)
	if v.Grace != nil || v.SignUpsOpen || v.Users != 61 {
		t.Errorf("checklist: %+v", v)
	}
	for _, kind := range []string{models.NotificationVerificationLost, models.NotificationVerificationGraceEnding, models.NotificationUserLimit} {
		if n := inApp(t, f, owner.ID, kind); n != 1 {
			t.Errorf("%d of %s", n, kind)
		}
	}
}

// A project that existed keeps taking people for its 60 days, whatever it
// has, and its owner is told at the first run.
func TestExistingProjectRealDB(t *testing.T) {
	f := api.New(t)
	owner, token := ownedProject(t, f)
	fill(t, f, 228)
	f.Exec(`INSERT INTO project_verifications (project_id, grace_reason, grace_ends_at) VALUES ($1, 'existing_project', NOW() + INTERVAL '60 days')`, f.App.ID)
	runDaily(t, f)
	runDaily(t, f)
	wantNotice(t, f, models.NoticeGraceStarted, "owner@example.com")
	if inApp(t, f, owner.ID, models.NotificationVerificationGrace) != 1 {
		t.Error("no notification")
	}
	f.Register(t, "n229@example.com", api.Password, &f.App.ID)
	wantNoNotice(t, f, "in the grace")
	v, _ := checklist(t, f, token)
	if v.Users != 229 || !v.SignUpsOpen || v.Grace == nil || v.Grace.Reason != models.GraceExistingProject {
		t.Errorf("checklist: %+v", v)
	}
	// One made now gets none.
	made := api.DecodeAs[models.Project](t, f.CreateProject(t, token, "brandnew", ""), http.StatusCreated)
	runDaily(t, f)
	f.Want(t, http.MethodGet, "/projects/"+made.ID.String()+"/verification", token, "", http.StatusOK, `"grace":null`)
}

// Another owner starts without the last one's identity and agreement.
func TestTransferLosesVerificationRealDB(t *testing.T) {
	f := api.New(t)
	_, token := ownedProject(t, f)
	next, _ := f.SignUp(t, "next@example.com")
	verify(t, f)
	f.Want(t, http.MethodPost, f.Path(":transfer"), token, `{"target_actor_id":"`+next.ID.String()+`"}`, http.StatusOK, "")
	sent := wantNotice(t, f, models.NoticeVerificationLost, "next@example.com")
	if !slices.Equal(sent.Missing, []models.ProjectRequirement{models.RequiresLegalIdentity, models.RequiresAgreement}) {
		t.Errorf("missing: %v", sent.Missing)
	}
}

// Publishing through the API makes the project verified at once, before the
// documents take effect, and withdrawing one undoes it. Both purge the
// directory.
func TestPublishingVerifiesRealDB(t *testing.T) {
	f := api.New(t)
	_, token := ownedProject(t, f)
	verify(t, f)
	cached := httpcache.Middleware(f.Handler)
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
	docs := f.Path("/legal-documents/terms")
	if !purges(http.MethodPost, docs+"/versions/1.0:withdraw", "", http.StatusOK) {
		t.Error("the directory keeps saying it's verified")
	}
	wantNotice(t, f, models.NoticeVerificationLost, "owner@example.com")
	if !purges(http.MethodPost, docs+"/versions", `{"change":"major","summary":"Again.","content":"Other text","affected_users":0}`, http.StatusOK) {
		t.Error("the directory doesn't learn that it's verified")
	}
	f.Want(t, http.MethodGet, "/directory/projects/"+f.App.ID.String(), "", "", http.StatusOK, `"verified":true`)
	if purges(http.MethodPost, docs+"/versions", `{"change":"revision","summary":"Typo.","content":"Better text"}`, http.StatusOK) {
		t.Error("nothing changed for the directory")
	}
}

// ── the two contacts ──────────────────────────────────────────────────────

// confirmationToken is the token of the last link sent, "" for none.
func confirmationToken(t *testing.T, f *api.API, to string) string {
	t.Helper()
	token := ""
	for _, m := range backendtest.Args[models.SupportEmailConfirmation](t, f.Jobs.Take(), "support_email_confirmation.send") {
		if m.ToEmail != to || m.BaseURL != "https://idx.test" || m.ExpiryHours != 48 {
			t.Fatalf("sent %+v", m)
		}
		token = m.Token
	}
	return token
}

func TestSupportEmailConfirmationRealDB(t *testing.T) {
	f := api.New(t)
	_, token := ownedProject(t, f)
	send := func(to string) string {
		t.Helper()
		f.Want(t, http.MethodPost, f.Path("/support-email:send-confirmation"), token, "", http.StatusNoContent, "")
		return confirmationToken(t, f, to)
	}
	setEmail := func(email string) {
		t.Helper()
		f.Want(t, http.MethodPatch, f.Path(""), token, `{"support_email":"`+email+`"}`, http.StatusOK, email)
	}
	confirm := func(link string, status int, want string) {
		t.Helper()
		f.Want(t, http.MethodPost, "/support-email:confirm", "", `{"token":"`+link+`"}`, status, want)
	}
	confirmed := func(want bool) {
		t.Helper()
		rec := f.Want(t, http.MethodGet, f.Path(""), token, "", http.StatusOK, "support_email_confirmed_at")
		if strings.Contains(rec.Body.String(), `"support_email_confirmed_at":null`) == want {
			t.Fatalf("confirmed: want %v, got %s", want, rec.Body.String())
		}
	}

	f.Want(t, http.MethodPost, f.Path("/support-email:send-confirmation"), token, "", http.StatusConflict, "support-email-not-set")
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
	f.Want(t, http.MethodPatch, f.Path(""), token, `{"description":"New."}`, http.StatusOK, "New.")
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
	f.Want(t, http.MethodPost, "/auth/verify-email", "", `{"token":"`+expired+`"}`, http.StatusBadRequest, "action-token-invalid")

	f.Want(t, http.MethodPost, f.Path("/support-email:send-confirmation"), token, "", http.StatusTooManyRequests, "rate-limited")

	seen := f.AuditLog(t, f.Path("/audit-log?action=project.support_email_confirmed"), token).Items
	if len(seen) != 1 || seen[0].ActorID != nil || seen[0].After != nil {
		t.Errorf("audit: %+v", seen)
	}
}

func TestDataProtectionContactRealDB(t *testing.T) {
	f := api.New(t)
	_, token := ownedProject(t, f)
	contact := f.Path("/data-protection-contact")
	policy := f.Path("/legal-documents/privacy_policy")
	for _, bad := range []string{
		`{"name":" ","email":"privacy@example.com"}`, `{"name":"Ana","email":"Ana <privacy@example.com>"}`, `{"name":"Ana","email":""}`,
		`{"name":"` + strings.Repeat("é", 201) + `","email":"privacy@example.com"}`, `{"name":"Ana"}`,
	} {
		f.Want(t, http.MethodPut, contact, token, bad, http.StatusBadRequest, "")
	}
	f.Want(t, http.MethodPut, contact, token, `{"name":" Ana  Example ","email":" privacy@example.com "}`, http.StatusOK,
		`"data_protection_contact":{"name":"Ana Example","email":"privacy@example.com"}`)

	// Public with the privacy policy, and nowhere else.
	f.Want(t, http.MethodGet, policy, "", "", http.StatusNotFound, "not-found")
	for _, kind := range []models.LegalDocumentKind{models.LegalTerms, models.LegalPrivacyPolicy} {
		_, err := f.DB.InsertLegalDocument(t.Context(), db.InsertLegalDocumentParams{
			Kind:        kind,
			ProjectID:   &f.App.ID,
			Major:       1,
			Change:      models.LegalMajor,
			Summary:     "First.",
			Content:     "Text",
			ContentHash: "hash",
			EffectiveAt: time.Now().AddDate(0, 0, 30),
		})
		api.Must(t, "publish", err)
	}
	f.Want(t, http.MethodGet, policy, "", "", http.StatusOK, "privacy@example.com")
	f.Want(t, http.MethodGet, policy+"/versions/1.0", "", "", http.StatusOK, "Ana Example")
	for _, elsewhere := range []string{f.Path("/legal-documents/terms"), policy + "/versions", "/directory/projects/" + f.App.ID.String()} {
		if rec := f.Want(t, http.MethodGet, elsewhere, "", "", http.StatusOK, ""); strings.Contains(rec.Body.String(), "privacy@example.com") {
			t.Errorf("%s shows the contact", elsewhere)
		}
	}
	if kept := f.Scalar(t, `SELECT COALESCE(string_agg(a::text, ' '), '') FROM audit_log a`); strings.Contains(kept, "privacy@example.com") || strings.Contains(kept, "Ana Example") {
		t.Error("the audit log has the contact")
	}

	f.Want(t, http.MethodDelete, f.Path(""), token, "", http.StatusNoContent, "")
	if rec := f.Want(t, http.MethodGet, policy, "", "", http.StatusOK, "Text"); strings.Contains(rec.Body.String(), "privacy@example.com") {
		t.Error("a deleted project's contact is still public")
	}
	if n := f.Scalar(t, `SELECT COUNT(*)::text FROM projects WHERE data_protection_name IS NOT NULL OR data_protection_email IS NOT NULL`); n != "0" {
		t.Error("the contact outlives the project")
	}
}
