package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/internal/emails"
	"IdentityX/internal/jobs"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testrepos"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
)

const banBody = `{"reason":"Broke the rules."}`

// platformAdmin makes an account with a platform role.
func (f *unifiedFixture) platformAdmin(t *testing.T, email string, role models.PlatformRole) (*models.Actor, string) {
	t.Helper()
	actor, token := f.signUp(t, email)
	_, err := f.r.PlatformRoles.Give(t.Context(), actor.ID, role, nil)
	mustNoErrApp(t, "role", err)
	return actor, token
}

func (f *unifiedFixture) want(t *testing.T, method, path, bearer, body string, status int, contains string) *httptest.ResponseRecorder {
	t.Helper()
	rec := f.do(t, method, path, bearer, body)
	if rec.Code != status || !strings.Contains(rec.Body.String(), contains) {
		t.Fatalf("%s %s: want %d %q, got %d: %s", method, path, status, contains, rec.Code, rec.Body.String())
	}
	return rec
}

// mail is the emails about moderation queued since the last call.
func (f *unifiedFixture) mail(t *testing.T) []emails.SendModerationEmailArgs {
	t.Helper()
	f.jobs.mu.Lock()
	defer f.jobs.mu.Unlock()
	var out []emails.SendModerationEmailArgs
	for _, job := range f.jobs.jobs {
		if m, ok := job.(emails.SendModerationEmailArgs); ok {
			out = append(out, m)
		}
	}
	f.jobs.jobs = nil
	return out
}

func (f *unifiedFixture) wantMail(t *testing.T, notice emails.ModerationNotice, to, contact string) emails.SendModerationEmailArgs {
	t.Helper()
	sent := f.mail(t)
	if len(sent) != 1 || sent[0].Notice != notice || sent[0].ToEmail != to || sent[0].ContactEmail != contact {
		t.Fatalf("want %s to %s about %s, got %+v", notice, to, contact, sent)
	}
	return sent[0]
}

// nextSecond waits until a new token is younger than what just ended the old
// ones: a token's time holds whole seconds.
func nextSecond() {
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(1050 * time.Millisecond)))
}

func actorBan(id uuid.UUID) string { return "/actors/" + id.String() + "/ban" }

func (f *unifiedFixture) userBan(id uuid.UUID) string {
	return "/projects/" + f.project.ID.String() + "/actors/" + id.String() + "/ban"
}

type bannedProblem struct {
	Type    string `json:"type"`
	Reason  string `json:"reason"`
	Contact string `json:"contact_email"`
}

func wantBanned(t *testing.T, rec *httptest.ResponseRecorder, contact string) {
	t.Helper()
	p := decodeAs[bannedProblem](t, rec, http.StatusForbidden)
	if !strings.HasSuffix(p.Type, "/account-banned") || p.Reason != "Broke the rules." || p.Contact != contact {
		t.Fatalf("got %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "data_access_token") {
		t.Fatal("a banned person gets no data access token")
	}
}

func TestWhoCanBanWhomRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	owner, ownerToken := f.signUp(t, "owner@example.com")
	f.giveProject(t, owner)
	_, admin := f.platformAdmin(t, "admin@example.com", models.PlatformRoleAdmin)
	super, superToken := f.platformAdmin(t, "super@example.com", models.PlatformRoleSuperAdmin)
	_, support := f.platformAdmin(t, "support@example.com", models.PlatformRoleSupport)
	member, memberToken := f.signUp(t, "member@example.com")
	f.exec(t, `INSERT INTO project_members (project_id, actor_id, role) VALUES ($1, $2, 'member')`, f.project.ID, member.ID)
	f.register(t, "user@example.com", legalTestPassword, &f.project.ID)
	user := f.actorByEmail(t, "user@example.com", &f.project.ID)
	userToken := decodeTokens(t, f.login(t, "user@example.com", legalTestPassword, &f.project.ID), http.StatusOK).AccessToken
	service, err := f.r.Actors.Register(t.Context(), models.Actor{ProjectID: &f.project.ID, Type: models.ServiceActorType, AuthMethod: models.APIKeyAuthMethod})
	mustNoErrApp(t, "service", err)
	projectBan := "/projects/" + f.project.ID.String() + "/ban"

	for name, c := range map[string]struct {
		token, path string
		status      int
		want        string
	}{
		"an owner bans the project":           {ownerToken, projectBan, http.StatusForbidden, "insufficient-role"},
		"support bans the project":            {support, projectBan, http.StatusForbidden, "insufficient-role"},
		"a user of it bans the project":       {userToken, projectBan, http.StatusUnauthorized, "platform-only"},
		"an owner bans a platform account":    {ownerToken, actorBan(member.ID), http.StatusForbidden, "insufficient-role"},
		"an admin bans a super admin":         {admin, actorBan(super.ID), http.StatusConflict, "not-bannable"},
		"a super admin bans themselves":       {superToken, actorBan(super.ID), http.StatusConflict, "not-bannable"},
		"an admin bans a project's user":      {admin, actorBan(user.ID), http.StatusConflict, "not-bannable"},
		"an admin bans in somebody's project": {admin, f.userBan(user.ID), http.StatusForbidden, "insufficient-role"},
		"a member bans a user":                {memberToken, f.userBan(user.ID), http.StatusForbidden, "insufficient-role"},
		"an owner bans a member as a user":    {ownerToken, f.userBan(member.ID), http.StatusNotFound, "not-found"},
		"an owner bans a service":             {ownerToken, f.userBan(service.ID), http.StatusConflict, "not-bannable"},
		"an owner bans nobody":                {ownerToken, f.userBan(uuid.New()), http.StatusNotFound, "not-found"},
		"an admin bans a project that isn't":  {admin, "/projects/" + uuid.New().String() + "/ban", http.StatusNotFound, "not-found"},
		"an owner warns the project":          {ownerToken, "/projects/" + f.project.ID.String() + "/warnings", http.StatusForbidden, "insufficient-role"},
	} {
		rec := f.do(t, http.MethodPost, c.path, c.token, banBody)
		if rec.Code != c.status || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if n := f.scalar(t, `SELECT COUNT(*)::text FROM bans`); n != "0" || len(f.mail(t)) != 0 {
		t.Errorf("a refused ban left %s bans or an email", n)
	}
	for body, want := range map[string]string{`{"reason":" \n "}`: "reason must say", `{}`: "reason", `{"reason":"` + strings.Repeat("a", 1001) + `"}`: "reason"} {
		f.want(t, http.MethodPost, projectBan, admin, body, http.StatusBadRequest, want)
	}

	// What each of them can do.
	f.want(t, http.MethodPost, f.userBan(user.ID), ownerToken, banBody, http.StatusCreated, `"email":"user@example.com"`)
	f.want(t, http.MethodPost, f.userBan(user.ID), ownerToken, banBody, http.StatusConflict, "already-banned")
	f.want(t, http.MethodPost, actorBan(member.ID), admin, banBody, http.StatusCreated, `"kind":"user"`)
	f.want(t, http.MethodPost, projectBan, admin, banBody, http.StatusCreated, `"kind":"project"`)
	f.want(t, http.MethodPost, projectBan, admin, banBody, http.StatusConflict, "already-banned")

	// Each list is its scope's, and the project doesn't learn who banned it.
	platform := f.want(t, http.MethodGet, "/bans", admin, "", http.StatusOK, "member@example.com").Body.String()
	if strings.Contains(platform, "user@example.com") || !strings.Contains(platform, f.project.ID.String()) {
		t.Errorf("platform bans: %s", platform)
	}
	f.want(t, http.MethodGet, "/bans", ownerToken, "", http.StatusForbidden, "insufficient-role")
	inProject := f.want(t, http.MethodGet, "/projects/"+f.project.ID.String()+"/bans", ownerToken, "", http.StatusOK, "user@example.com").Body.String()
	if strings.Contains(inProject, "member@example.com") || strings.Contains(inProject, `"kind":"project"`) {
		t.Errorf("project bans: %s", inProject)
	}
	f.want(t, http.MethodGet, projectBan, ownerToken, "", http.StatusOK, `"banned_by":null`)
	if rec := f.do(t, http.MethodGet, projectBan, admin, ""); strings.Contains(rec.Body.String(), `"banned_by":null`) {
		t.Errorf("an admin has to see who: %s", rec.Body.String())
	}
	f.want(t, http.MethodDelete, projectBan, ownerToken, "", http.StatusForbidden, "insufficient-role")
	f.want(t, http.MethodDelete, f.userBan(user.ID), admin, "", http.StatusForbidden, "insufficient-role")
	f.want(t, http.MethodDelete, f.userBan(user.ID), ownerToken, "", http.StatusNoContent, "")
	f.want(t, http.MethodDelete, f.userBan(user.ID), ownerToken, "", http.StatusNotFound, "not-found")

}

// The platform's log has the admin; the project's only what happened.
func TestAuditLogOfABanRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	owner, ownerToken := f.signUp(t, "owner@example.com")
	f.giveProject(t, owner)
	adminActor, admin := f.platformAdmin(t, "admin@example.com", models.PlatformRoleAdmin)
	adminID := adminActor.ID
	f.want(t, http.MethodPost, "/projects/"+f.project.ID.String()+"/ban", admin, banBody, http.StatusCreated, "")
	path := "/projects/" + f.project.ID.String() + "/audit-log"
	seen := f.auditLog(t, path+"?action=project.banned", ownerToken).Items
	if len(seen) != 1 || seen[0].ActorID != nil || seen[0].ActorKind != models.AuditActorSystem || seen[0].IP != nil || seen[0].UserAgent != nil {
		t.Errorf("the project's log tells who: %+v", seen)
	}
	if asked := f.auditLog(t, path+"?actor_id="+adminID.String(), ownerToken).Items; len(asked) != 0 {
		t.Errorf("asking for the admin finds them: %+v", asked)
	}
	full := f.auditLog(t, "/audit-log?action=project.banned", admin).Items
	if len(full) != 1 || full[0].ActorID == nil || *full[0].ActorID != adminID {
		t.Errorf("the platform's log: %+v", full)
	}
	if kept := f.scalar(t, `SELECT string_agg(a::text, ' ') FROM audit_log a`); strings.Contains(kept, "Broke the rules") {
		t.Error("the audit log has the reason, which is free text about a person")
	}
}

func TestBannedUserRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	project := &f.project.ID
	owner, ownerToken := f.signUp(t, "owner@example.com")
	f.giveProject(t, owner)
	f.register(t, "user@example.com", legalTestPassword, project)
	user := f.actorByEmail(t, "user@example.com", project)
	mustNoErrApp(t, "verify", f.r.Actors.SetVerifiedAt(t.Context(), user.ID, time.Now()))
	f.provider.as("google-user", "user@example.com")
	decodeTokens(t, f.oauthSignIn(t, project), http.StatusCreated)
	session := decodeTokens(t, f.login(t, "user@example.com", legalTestPassword, project), http.StatusOK)

	f.want(t, http.MethodPost, f.userBan(user.ID), ownerToken, banBody, http.StatusCreated, "")
	sent := f.wantMail(t, emails.AccountBanned, "user@example.com", "contact@idx.test")
	if sent.Scope != "App" || sent.Reason != "Broke the rules." || sent.Platform {
		t.Errorf("mail: %+v", sent)
	}

	// Sessions end at once, for good.
	f.want(t, http.MethodGet, "/auth/introspect", session.AccessToken, "", http.StatusUnauthorized, "token-revoked")
	refresh := func(token string) *httptest.ResponseRecorder {
		return f.do(t, http.MethodPost, "/auth/refresh", "", "", "Refresh-Token", token)
	}
	wantProblem(t, refresh(session.RefreshToken), http.StatusUnauthorized, "token-revoked")
	// Every way in is refused, and only to who proves the account.
	wantBanned(t, f.login(t, "user@example.com", legalTestPassword, project), "contact@idx.test")
	wantBanned(t, f.oauthSignIn(t, project), "contact@idx.test")
	wantProblem(t, f.login(t, "user@example.com", "Wr0ngPassword!", project), http.StatusUnauthorized, "invalid-credentials")
	f.exec(t, `UPDATE projects SET support_email = 'help@app.example' WHERE id = $1`, f.project.ID)
	wantBanned(t, f.login(t, "user@example.com", legalTestPassword, project), "help@app.example")
	refused := f.auditLog(t, "/projects/"+f.project.ID.String()+"/audit-log?action=user.login&target_id="+user.ID.String(), ownerToken).Items
	if len(refused) == 0 || refused[0].Outcome != models.AuditFailure || !strings.Contains(string(*refused[0].After), `"banned"`) {
		t.Errorf("a refused sign-in has to show: %+v", refused)
	}

	// Another scope isn't theirs to close.
	decodeTokens(t, f.oauthOrRegister(t, "user@example.com"), http.StatusOK)

	nextSecond()
	f.want(t, http.MethodDelete, f.userBan(user.ID), ownerToken, "", http.StatusNoContent, "")
	f.wantMail(t, emails.AccountUnbanned, "user@example.com", "help@app.example")
	if n := f.scalar(t, `SELECT COUNT(*)::text FROM ban_identities`); n != "0" {
		t.Errorf("lifting the ban kept %s hashes", n)
	}
	f.want(t, http.MethodGet, "/auth/introspect", session.AccessToken, "", http.StatusUnauthorized, "token-revoked")
	wantProblem(t, refresh(session.RefreshToken), http.StatusUnauthorized, "token-revoked")
	nextSecond()
	again := decodeTokens(t, f.login(t, "user@example.com", legalTestPassword, project), http.StatusOK)
	f.want(t, http.MethodGet, "/auth/introspect", again.AccessToken, "", http.StatusOK, "user@example.com")
	decodeTokens(t, refresh(again.RefreshToken), http.StatusOK)
}

// oauthOrRegister makes a platform account with the email and signs in.
func (f *unifiedFixture) oauthOrRegister(t *testing.T, email string) *httptest.ResponseRecorder {
	t.Helper()
	f.register(t, email, legalTestPassword, nil)
	return f.login(t, email, legalTestPassword, nil)
}

// A right password of a banned account isn't a guess, so it never runs the
// address out of attempts.
func TestBannedLoginIsNoFailedLoginRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	user, _ := f.signUp(t, "user@example.com")
	_, admin := f.platformAdmin(t, "admin@example.com", models.PlatformRoleAdmin)
	f.want(t, http.MethodPost, actorBan(user.ID), admin, banBody, http.StatusCreated, "")
	for range 15 {
		wantBanned(t, f.login(t, "user@example.com", legalTestPassword, nil), "contact@idx.test")
	}
}

// A login, a sign-up or a refresh that read the database before the ban
// committed gets its tokens after. They must be dead.
func TestBanBeatsWhatRacedItRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	project := &f.project.ID
	for name, c := range map[string]struct {
		insert string
		target func(user *models.Actor) uuid.UUID
	}{
		"ban of the user":    {`INSERT INTO bans (kind, project_id, actor_id, reason, banned_by) SELECT 'user', project_id, id, 'x', id FROM actors WHERE id = $1`, func(u *models.Actor) uuid.UUID { return u.ID }},
		"ban of the project": {`INSERT INTO bans (kind, project_id, reason, banned_by) SELECT 'project', id, 'x', owner_id FROM projects WHERE id = $1`, func(*models.Actor) uuid.UUID { return f.project.ID }},
	} {
		t.Run(name, func(t *testing.T) {
			f.exec(t, `DELETE FROM bans`)
			email := "racer-" + uuid.New().String()[:8] + "@example.com"
			f.register(t, email, legalTestPassword, project)
			before := decodeTokens(t, f.login(t, email, legalTestPassword, project), http.StatusOK)

			tx, err := f.pool.Begin(t.Context())
			mustNoErrApp(t, "begin", err)
			defer func() { _ = tx.Rollback(context.Background()) }()
			_, err = tx.Exec(t.Context(), c.insert, c.target(f.actorByEmail(t, email, project)))
			mustNoErrApp(t, "ban", err)
			nextSecond() // the ban's own time is well before the tokens'
			raced := []models.UserTokensOutput{
				decodeTokens(t, f.login(t, email, legalTestPassword, project), http.StatusOK),
				decodeTokens(t, f.do(t, http.MethodPost, "/auth/refresh", "", "", "Refresh-Token", before.RefreshToken), http.StatusOK),
			}
			mustNoErrApp(t, "commit", tx.Commit(t.Context()))

			dead := func(when string) {
				t.Helper()
				for _, tokens := range raced {
					rec := f.do(t, http.MethodGet, "/auth/introspect", tokens.AccessToken, "")
					again := f.do(t, http.MethodPost, "/auth/refresh", "", "", "Refresh-Token", tokens.RefreshToken)
					if rec.Code != http.StatusUnauthorized || again.Code != http.StatusUnauthorized {
						t.Errorf("%s: the session answers %d and refreshes with %d", when, rec.Code, again.Code)
					}
				}
			}
			dead("banned")
			nextSecond()
			f.exec(t, `UPDATE bans SET lifted_at = NOW()`)
			dead("lifted")
		})
	}
}

func TestBanEvasionRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	project := &f.project.ID
	owner, ownerToken := f.signUp(t, "owner@example.com")
	f.giveProject(t, owner)
	f.exec(t, `INSERT INTO actors (project_id, auth_method, email, type, verified_at) VALUES ($1, 'google', 'bad@example.com', 'human', NOW())`, f.project.ID)
	bad := f.actorByEmail(t, "bad@example.com", project)
	f.exec(t, `INSERT INTO actor_external_identities (actor_id, provider, subject, email) VALUES ($1, 'google', 'g-bad', 'other@example.com')`, bad.ID)
	// They had another address yesterday, and are changing this one now.
	f.exec(t, `INSERT INTO email_change_requests (actor_id, old_email, new_email, old_token_hash, new_token_hash, expires_at, completed_at)
		VALUES ($1, 'earlier@example.com', 'bad@example.com', 'a', 'b', NOW() + INTERVAL '1 hour', NOW())`, bad.ID)
	f.exec(t, `INSERT INTO email_change_requests (actor_id, old_email, new_email, old_token_hash, new_token_hash, expires_at)
		VALUES ($1, 'bad@example.com', 'later@example.com', 'c', 'd', NOW() + INTERVAL '1 hour')`, bad.ID)
	f.want(t, http.MethodPost, f.userBan(bad.ID), ownerToken, banBody, http.StatusCreated, "")
	if n := f.scalar(t, `SELECT COUNT(*)::text FROM email_change_requests WHERE completed_at IS NULL`); n != "0" {
		t.Error("the change of email could still be confirmed")
	}
	if got := f.scalar(t, `SELECT string_agg(hash, ' ') FROM ban_identities`); strings.Contains(got, "@") || strings.Contains(got, "g-bad") {
		t.Errorf("stored in the clear: %s", got)
	}

	// The account goes, and comes to nothing.
	f.exec(t, `UPDATE actors SET deactivated_at = NOW() - INTERVAL '31 days' WHERE id = $1`, bad.ID)
	purge := jobs.NewEraser(sqlc.New(f.pool), database.NewPGXTxRunner(f.pool), f.r.Audit(), testrepos.Hasher(), testrepos.NoQueue{})
	// Something they managed to link after the ban goes in the hashes too.
	f.exec(t, `INSERT INTO actor_external_identities (actor_id, provider, subject, email) VALUES ($1, 'github', 'gh-bad', 'hub@example.com')`, bad.ID)
	mustNoErrApp(t, "purge", purge.PurgeAccounts(t.Context(), jobs.PurgeDeactivatedActorsArgs{}))
	if f.countHumans(t, "bad@example.com", project) != 0 {
		t.Fatal("a ban must not hold back the purge")
	}

	// A password sign-up tells a stranger no more than a taken email does.
	f.register(t, "taken@example.com", legalTestPassword, project)
	taken := f.do(t, http.MethodPost, "/auth/register"+scopeQuery(project), "", signUpBody("taken@example.com", "[]"))
	for _, email := range []string{"bad@example.com", " BAD@Example.com ", "earlier@example.com", "other@example.com", "hub@example.com"} {
		rec := f.do(t, http.MethodPost, "/auth/register"+scopeQuery(project), "", signUpBody(strings.TrimSpace(email), "[]"))
		if rec.Code != http.StatusConflict || rec.Body.String() != taken.Body.String() {
			t.Errorf("%s: %d %s, while a taken one gets %s", email, rec.Code, rec.Body.String(), taken.Body.String())
		}
	}
	// A provider proves who they are, so they are told.
	for sub, email := range map[string]string{"g-bad": "fresh@example.com", "g-new": "Bad@example.com"} {
		f.provider.as(sub, email)
		wantBanned(t, f.oauthSignIn(t, project), "contact@idx.test")
	}
	f.provider.asUnverified("g-liar", "bad@example.com")
	wantProblem(t, f.oauthSignIn(t, project), http.StatusConflict, "email-taken-for-scope")
	// Nor through an account they have under another email.
	f.register(t, "friend@example.com", legalTestPassword, project)
	friend := f.actorByEmail(t, "friend@example.com", project)
	mustNoErrApp(t, "verify", f.r.Actors.SetVerifiedAt(t.Context(), friend.ID, time.Now()))
	f.provider.as("g-bad", "friend@example.com")
	wantBanned(t, f.oauthSignIn(t, project), "contact@idx.test")
	friendToken := decodeTokens(t, f.login(t, "friend@example.com", legalTestPassword, project), http.StatusOK).AccessToken
	wantBanned(t, f.linkCallback(t, "google", friendToken, f.linkState(t, friendToken)), "contact@idx.test")
	f.exec(t, `INSERT INTO email_change_requests (actor_id, old_email, new_email, old_token_hash, new_token_hash, expires_at, old_confirmed_at)
		VALUES ($1, 'friend@example.com', 'bad@example.com', 'e', encode(digest('raw', 'sha256'), 'hex'), NOW() + INTERVAL '1 hour', NOW())`, friend.ID)
	f.want(t, http.MethodPost, "/auth/change-email:confirm", "", `{"token":"raw"}`, http.StatusConflict, "email-taken-for-scope")
	// Nor made by the project's own servers.
	f.want(t, http.MethodPost, "/projects/"+f.project.ID.String()+"/actors", ownerToken, `{"auth_method":"password","type":"human","email":"bad@example.com"}`, http.StatusConflict, "email-taken-for-scope")

	// The ban is of this project only.
	f.register(t, "bad@example.com", legalTestPassword, nil)

	// The admins find whose ban it is by the email, though the account is gone.
	bans := "/projects/" + f.project.ID.String() + "/bans?email="
	f.want(t, http.MethodGet, bans+"Bad@example.com", ownerToken, "", http.StatusOK, bad.ID.String())
	f.want(t, http.MethodGet, bans+"nobody@example.com", ownerToken, "", http.StatusOK, `"items":[]`)
	f.mail(t)
	f.want(t, http.MethodDelete, f.userBan(bad.ID), ownerToken, "", http.StatusNoContent, "")
	if sent := f.mail(t); len(sent) != 0 {
		t.Errorf("there's no address left to write to: %+v", sent)
	}
	f.register(t, "bad@example.com", legalTestPassword, project)
}

// A ban and a deactivation don't mix: signing in lifts neither, and the
// account is still deleted on its day.
func TestBannedAndDeactivatedRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	user, token := f.signUp(t, "user@example.com")
	_, admin := f.platformAdmin(t, "admin@example.com", models.PlatformRoleAdmin)
	f.want(t, http.MethodPost, "/auth/deactivate", token, `{}`, http.StatusNoContent, "")
	f.want(t, http.MethodPost, actorBan(user.ID), admin, banBody, http.StatusCreated, "")
	wantBanned(t, f.login(t, "user@example.com", legalTestPassword, nil), "contact@idx.test")
	if f.scalar(t, `SELECT (deactivated_at IS NOT NULL)::text FROM actors WHERE id = $1`, user.ID) != "true" {
		t.Error("a refused sign-in brought the account back")
	}
	f.exec(t, `UPDATE actors SET deactivated_at = NOW() - INTERVAL '31 days' WHERE id = $1`, user.ID)
	purge := jobs.NewEraser(sqlc.New(f.pool), database.NewPGXTxRunner(f.pool), f.r.Audit(), testrepos.Hasher(), testrepos.NoQueue{})
	mustNoErrApp(t, "purge", purge.PurgeAccounts(t.Context(), jobs.PurgeDeactivatedActorsArgs{}))
	if f.countHumans(t, "user@example.com", nil) != 0 || f.scalar(t, `SELECT (COUNT(*) > 0)::text FROM ban_identities`) != "true" {
		t.Error("the account goes on its day, and the hashes stay")
	}
	wantProblem(t, f.do(t, http.MethodPost, "/auth/register", "", signUpBody("user@example.com", "[]")), http.StatusConflict, "email-taken-for-scope")
}

func (f *unifiedFixture) apiKey(t *testing.T, token string, projectID uuid.UUID) string {
	t.Helper()
	rec := f.do(t, http.MethodPost, "/projects/"+projectID.String()+"/api_keys", token, `{"name":"server","env":"live"}`)
	return decodeAs[struct {
		RawKey string `json:"raw_key"`
	}](t, rec, http.StatusCreated).RawKey
}

func TestBannedProjectRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	project := &f.project.ID
	owner, ownerToken := f.signUp(t, "owner@example.com")
	f.giveProject(t, owner)
	f.exec(t, `UPDATE projects SET show_on_profile = TRUE WHERE id = $1`, f.project.ID)
	f.exec(t, `INSERT INTO profiles (actor_id, handle, visibility, profile, schema_version, outdated) VALUES ($1, 'owner', 'public', '{}', 1, false)`, owner.ID)
	_, admin := f.platformAdmin(t, "admin@example.com", models.PlatformRoleAdmin)
	f.register(t, "user@example.com", legalTestPassword, project)
	f.register(t, "banned@example.com", legalTestPassword, project)
	session := decodeTokens(t, f.login(t, "user@example.com", legalTestPassword, project), http.StatusOK)
	key := f.apiKey(t, ownerToken, f.project.ID)
	keyWorks := func() bool {
		return f.do(t, http.MethodGet, "/auth/introspect", "", "", "X-API-KEY", key).Code == http.StatusOK
	}
	listed := func() bool {
		return strings.Contains(f.do(t, http.MethodGet, "/directory/projects", "", "").Body.String(), f.project.ID.String())
	}
	shown := func() bool {
		return strings.Contains(f.do(t, http.MethodGet, "/profiles/by-handle/owner/projects", "", "").Body.String(), f.project.ID.String())
	}
	if !keyWorks() || !listed() || !shown() {
		t.Fatalf("before the ban: key %v, listed %v, shown %v", keyWorks(), listed(), shown())
	}
	path := "/projects/" + f.project.ID.String() + "/ban"
	f.want(t, http.MethodPost, path, admin, banBody, http.StatusCreated, "")
	f.wantMail(t, emails.ProjectBanned, "owner@example.com", "contact@idx.test")
	f.want(t, http.MethodGet, "/me/notifications?kind=project_banned", ownerToken, "", http.StatusOK, `"reason":"Broke the rules."`)
	if keyWorks() || listed() || shown() {
		t.Errorf("banned: key %v, listed %v, shown %v", keyWorks(), listed(), shown())
	}
	f.want(t, http.MethodGet, "/directory/projects/"+f.project.ID.String(), "", "", http.StatusNotFound, "not-found")
	if n := f.scalar(t, `SELECT COUNT(*)::text FROM active_humans WHERE project_id = $1`, f.project.ID); n != "0" {
		t.Errorf("%s people of a banned project still get notices", n)
	}

	refused := func(what string, rec *httptest.ResponseRecorder, withToken bool) string {
		t.Helper()
		p := decodeAs[overdueProblem](t, rec, http.StatusForbidden)
		if !strings.HasSuffix(p.Type, "/project-banned") || (p.Token != "") != withToken {
			t.Fatalf("%s: %s", what, rec.Body.String())
		}
		return p.Token
	}
	f.want(t, http.MethodGet, "/auth/introspect", session.AccessToken, "", http.StatusUnauthorized, "token-revoked")
	wantProblem(t, f.do(t, http.MethodPost, "/auth/refresh", "", "", "Refresh-Token", session.RefreshToken), http.StatusUnauthorized, "token-revoked")
	refused("sign-up", f.do(t, http.MethodPost, "/auth/register"+scopeQuery(project), "", signUpBody("new@example.com", "[]")), false)
	f.provider.as("newcomer", "newcomer@example.com")
	refused("social sign-up", f.oauthSignIn(t, project), false)
	// Its people take their data and leave, though their sessions are over.
	leaving := refused("login", f.login(t, "user@example.com", legalTestPassword, project), true)
	f.want(t, http.MethodGet, "/me/export", leaving, "", http.StatusOK, "user@example.com")
	f.want(t, http.MethodGet, "/me/notifications", leaving, "", http.StatusUnauthorized, "invalid-token")
	f.want(t, http.MethodPost, "/auth/deactivate", leaving, `{}`, http.StatusNoContent, "")
	// But not who was banned from it, not even with a token from before.
	early := refused("login", f.login(t, "banned@example.com", legalTestPassword, project), true)
	f.want(t, http.MethodPost, f.userBan(f.actorByEmail(t, "banned@example.com", project).ID), ownerToken, banBody, http.StatusCreated, "")
	f.want(t, http.MethodGet, "/me/export", early, "", http.StatusUnauthorized, "")
	wantBanned(t, f.login(t, "banned@example.com", legalTestPassword, project), "contact@idx.test")
	// Its owner isn't banned.
	f.want(t, http.MethodGet, "/projects/"+f.project.ID.String(), ownerToken, "", http.StatusOK, "App")

	f.mail(t)
	f.want(t, http.MethodDelete, path, admin, "", http.StatusNoContent, "")
	f.wantMail(t, emails.ProjectUnbanned, "owner@example.com", "contact@idx.test")
	if !keyWorks() || !listed() || !shown() {
		t.Errorf("lifted: key %v, listed %v, shown %v", keyWorks(), listed(), shown())
	}
	f.want(t, http.MethodGet, "/auth/introspect", session.AccessToken, "", http.StatusUnauthorized, "token-revoked")
	decodeTokens(t, f.login(t, "user@example.com", legalTestPassword, project), http.StatusOK) // and the account is back
}

// The personal projects of a banned owner close, and their organizations'
// don't. What they offered or were offered is settled.
func TestBannedOwnerRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	f.publishAgreement(t, 1, time.Now().Add(-time.Hour))
	owner, ownerToken := f.signUp(t, "owner@example.com")
	other, otherToken := f.signUp(t, "other@example.com")
	_, admin := f.platformAdmin(t, "admin@example.com", models.PlatformRoleAdmin)
	personal := decodeAs[models.Project](t, f.createProject(t, ownerToken, "personal", ""), http.StatusCreated)
	offered := decodeAs[models.Project](t, f.createProject(t, ownerToken, "offered", ""), http.StatusCreated)
	theirs := decodeAs[models.Project](t, f.createProject(t, otherToken, "theirs", ""), http.StatusCreated)
	org, err := f.r.Organizations.Create(t.Context(), models.Organization{OwnerID: owner.ID, Name: "Org", Slug: "someorg"})
	mustNoErrApp(t, "org", err)
	for actor, role := range map[uuid.UUID]models.OrganizationRole{owner.ID: models.OrganizationRoleOwner, other.ID: models.OrganizationRoleAdmin} {
		mustNoErrApp(t, "member", f.r.Organizations.AddMember(t.Context(), models.OrganizationMember{OrganizationID: org.ID, ActorID: actor, Role: role}))
	}
	inOrg := decodeAs[models.Project](t, f.createProject(t, ownerToken, "inorg", `,"organization_id":"`+org.ID.String()+`"`), http.StatusCreated)
	for _, p := range []uuid.UUID{personal.ID, inOrg.ID} {
		f.register(t, "user@example.com", legalTestPassword, &p)
	}
	keys := map[string]string{"personal": f.apiKey(t, ownerToken, personal.ID), "own, for the organization's": f.apiKey(t, ownerToken, inOrg.ID), "a colleague's": f.apiKey(t, otherToken, inOrg.ID)}

	f.requireLegal()
	transfer := func(project uuid.UUID, token string, to uuid.UUID) *httptest.ResponseRecorder {
		return f.do(t, http.MethodPost, "/projects/"+project.String()+":transfer", token, `{"target_actor_id":"`+to.String()+`"}`)
	}
	wantProblem(t, transfer(offered.ID, ownerToken, other.ID), http.StatusOK, `"status":"pending"`)
	wantProblem(t, transfer(theirs.ID, otherToken, owner.ID), http.StatusOK, `"status":"pending"`)
	f.want(t, http.MethodPost, "/organizations/"+org.ID.String()+":transfer-ownership", ownerToken, `{"new_owner_id":"`+other.ID.String()+`"}`, http.StatusOK, `"status":"pending"`)
	invite := decodeAs[models.Invitation](t, f.do(t, http.MethodPost, "/projects/"+personal.ID.String()+"/invitations", ownerToken, `{"email":"other@example.com","role":"admin"}`), http.StatusCreated)
	received := decodeAs[models.Invitation](t, f.do(t, http.MethodPost, "/projects/"+theirs.ID.String()+"/invitations", otherToken, `{"email":"owner@example.com","role":"admin"}`), http.StatusCreated)

	f.want(t, http.MethodPost, actorBan(owner.ID), admin, banBody, http.StatusCreated, "")
	if sent := f.wantMail(t, emails.AccountBanned, "owner@example.com", "contact@idx.test"); !sent.Platform || sent.Scope != "IdentityX" {
		t.Errorf("mail: %+v", sent)
	}
	f.want(t, http.MethodGet, "/projects", ownerToken, "", http.StatusUnauthorized, "token-revoked")
	// They can't accept a document either, so their being late must not close
	// what the ban leaves open.
	wantProblem(t, f.login(t, "user@example.com", legalTestPassword, &personal.ID), http.StatusForbidden, "project-banned")
	decodeTokens(t, f.login(t, "user@example.com", legalTestPassword, &inOrg.ID), http.StatusOK)
	directory := f.do(t, http.MethodGet, "/directory/projects", "", "").Body.String()
	if strings.Contains(directory, personal.ID.String()) || !strings.Contains(directory, inOrg.ID.String()) {
		t.Errorf("directory: %s", directory)
	}
	for name, raw := range keys {
		works := f.do(t, http.MethodGet, "/auth/introspect", "", "", "X-API-KEY", raw).Code == http.StatusOK
		if works != (name == "a colleague's") {
			t.Errorf("the key %s works: %v", name, works)
		}
	}

	status := func(id uuid.UUID, column string) string {
		return f.scalar(t, `SELECT status FROM ownership_transfers WHERE `+column+` = $1 ORDER BY id DESC LIMIT 1`, id)
	}
	if status(offered.ID, "project_id") != "cancelled" || status(theirs.ID, "project_id") != "cancelled" || status(org.ID, "organization_id") != "pending" {
		t.Error("their own project and what they were offered stay; the organization can still go")
	}
	if got := f.scalar(t, `SELECT status FROM invitations WHERE id = $1`, invite.ID); got != "revoked" {
		t.Errorf("what they sent is %s", got)
	}
	// Its project would learn of the ban from it.
	if got := f.scalar(t, `SELECT status FROM invitations WHERE id = $1`, received.ID); got != "pending" {
		t.Errorf("what they got is %s", got)
	}
	wantProblem(t, transfer(theirs.ID, otherToken, owner.ID), http.StatusConflict, "owner-unavailable")
	wantProblem(t, f.do(t, http.MethodPost, "/projects/"+theirs.ID.String()+":transfer", otherToken, `{"target_organization_id":"`+org.ID.String()+`"}`), http.StatusConflict, "owner-unavailable")
	wantProblem(t, f.createProject(t, otherToken, "newinorg", `,"organization_id":"`+org.ID.String()+`"`), http.StatusConflict, "owner-unavailable")

	// The colleague still takes the organization over.
	var pending struct {
		Items []models.OwnershipTransfer `json:"items"`
	}
	mustNoErrApp(t, "decode", json.Unmarshal(f.want(t, http.MethodGet, "/me/transfers", otherToken, "", http.StatusOK, "Org").Body.Bytes(), &pending))
	f.want(t, http.MethodPost, "/transfers/"+pending.Items[0].ID.String()+":accept", otherToken, `{"agreement_version":"1.0"}`, http.StatusOK, `"status":"accepted"`)

	f.legalOps.Required = false
	wantProblem(t, transfer(theirs.ID, otherToken, owner.ID), http.StatusConflict, "owner-unavailable")
	f.want(t, http.MethodDelete, actorBan(owner.ID), admin, "", http.StatusNoContent, "")
	decodeTokens(t, f.login(t, "user@example.com", legalTestPassword, &personal.ID), http.StatusOK)
	if status(offered.ID, "project_id") != "cancelled" {
		t.Error("lifting the ban brings no offer back")
	}
}

func TestWarningsRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	owner, ownerToken := f.signUp(t, "owner@example.com")
	f.exec(t, `UPDATE organizations SET owner_id = $1 WHERE id = $2`, owner.ID, *f.project.OrganizationID)
	f.exec(t, `INSERT INTO org_members (organization_id, actor_id, role) VALUES ($1, $2, 'owner')`, *f.project.OrganizationID, owner.ID)
	_, admin := f.platformAdmin(t, "admin@example.com", models.PlatformRoleAdmin)
	_, stranger := f.signUp(t, "stranger@example.com")
	path := "/projects/" + f.project.ID.String() + "/warnings"

	f.want(t, http.MethodPost, path, admin, `{"reason":"No terms."}`, http.StatusCreated, `"deadline":null`)
	if sent := f.wantMail(t, emails.ProjectWarned, "owner@example.com", "contact@idx.test"); sent.Deadline != nil {
		t.Errorf("mail: %+v", sent)
	}
	f.want(t, http.MethodPost, path, admin, `{"reason":"No terms.","deadline":"2020-01-01T00:00:00Z"}`, http.StatusBadRequest, "deadline must be in the future")
	at := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Second)
	f.want(t, http.MethodPost, path, admin, `{"reason":"Still none.","deadline":"`+at.Format(time.RFC3339)+`"}`, http.StatusCreated, `"reason":"Still none."`)
	if sent := f.wantMail(t, emails.ProjectWarned, "owner@example.com", "contact@idx.test"); sent.Deadline == nil || !sent.Deadline.Equal(at) {
		t.Errorf("mail: %+v", sent)
	}
	f.want(t, http.MethodGet, "/me/notifications?kind=project_warning", ownerToken, "", http.StatusOK, `"unread_count":2`)
	f.want(t, http.MethodGet, path, ownerToken, "", http.StatusOK, `"warned_by":null`)
	if body := f.want(t, http.MethodGet, path, admin, "", http.StatusOK, "Still none.").Body.String(); strings.Contains(body, `"warned_by":null`) {
		t.Errorf("an admin has to see who: %s", body)
	}
	f.want(t, http.MethodGet, path, stranger, "", http.StatusForbidden, "insufficient-role")
	// A warning closes nothing.
	f.register(t, "user@example.com", legalTestPassword, &f.project.ID)
}
