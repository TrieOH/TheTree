package moderation_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/internal/testsetup/api"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/jobs/jobstest"
)

// mail is the emails about moderation queued since the last call.
func mail(t *testing.T, f *api.API) []models.ModerationEmail {
	t.Helper()
	return jobstest.Args[models.ModerationEmail](t, f.Jobs.Take(), "moderation_email.send")
}

func wantMail(t *testing.T, f *api.API, notice models.ModerationNotice, to, contact string) models.ModerationEmail {
	t.Helper()
	sent := mail(t, f)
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

type bannedProblem struct {
	Type    string `json:"type"`
	Reason  string `json:"reason"`
	Contact string `json:"contact_email"`
}

func wantBanned(t *testing.T, rec *httptest.ResponseRecorder, contact string) {
	t.Helper()
	p := api.DecodeAs[bannedProblem](t, rec, http.StatusForbidden)
	if !strings.HasSuffix(p.Type, "/account-banned") || p.Reason != "Broke the rules." || p.Contact != contact {
		t.Fatalf("got %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "data_access_token") {
		t.Fatal("a banned person gets no data access token")
	}
}

func TestWhoCanBanWhomRealDB(t *testing.T) {
	f := api.New(t)
	owner, ownerToken := f.SignUp(t, "owner@example.com")
	f.GiveProject(t, owner)
	_, admin := f.PlatformAdmin(t, "admin@example.com", models.PlatformRoleAdmin)
	super, superToken := f.PlatformAdmin(t, "super@example.com", models.PlatformRoleSuperAdmin)
	_, support := f.PlatformAdmin(t, "support@example.com", models.PlatformRoleSupport)
	member, memberToken := f.SignUp(t, "member@example.com")
	f.Exec(`INSERT INTO project_members (project_id, actor_id, role) VALUES ($1, $2, 'member')`, f.App.ID, member.ID)
	f.Register(t, "user@example.com", api.Password, &f.App.ID)
	user := f.ActorByEmail(t, "user@example.com", &f.App.ID)
	userToken := api.DecodeTokens(t, f.Login(t, "user@example.com", api.Password, &f.App.ID), http.StatusOK).AccessToken
	service := f.Service(t, f.App.ID)
	projectBan := "/projects/" + f.App.ID.String() + "/ban"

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
		"an admin bans in somebody's project": {admin, f.UserBan(user.ID), http.StatusForbidden, "insufficient-role"},
		"a member bans a user":                {memberToken, f.UserBan(user.ID), http.StatusForbidden, "insufficient-role"},
		"an owner bans a member as a user":    {ownerToken, f.UserBan(member.ID), http.StatusNotFound, "not-found"},
		"an owner bans a service":             {ownerToken, f.UserBan(service.ID), http.StatusConflict, "not-bannable"},
		"an owner bans nobody":                {ownerToken, f.UserBan(uuid.New()), http.StatusNotFound, "not-found"},
		"an admin bans a project that isn't":  {admin, "/projects/" + uuid.New().String() + "/ban", http.StatusNotFound, "not-found"},
		"an owner warns the project":          {ownerToken, "/projects/" + f.App.ID.String() + "/warnings", http.StatusForbidden, "insufficient-role"},
	} {
		rec := f.Do(t, http.MethodPost, c.path, c.token, api.BanBody)
		if rec.Code != c.status || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if n := f.Scalar(t, `SELECT COUNT(*)::text FROM bans`); n != "0" || len(mail(t, f)) != 0 {
		t.Errorf("a refused ban left %s bans or an email", n)
	}
	for body, want := range map[string]string{`{"reason":" \n "}`: "reason must say", `{}`: "reason", `{"reason":"` + strings.Repeat("a", 1001) + `"}`: "reason"} {
		f.Want(t, http.MethodPost, projectBan, admin, body, http.StatusBadRequest, want)
	}

	// What each of them can do.
	f.Want(t, http.MethodPost, f.UserBan(user.ID), ownerToken, api.BanBody, http.StatusCreated, `"email":"user@example.com"`)
	f.Want(t, http.MethodPost, f.UserBan(user.ID), ownerToken, api.BanBody, http.StatusConflict, "already-banned")
	f.Want(t, http.MethodPost, actorBan(member.ID), admin, api.BanBody, http.StatusCreated, `"kind":"user"`)
	f.Want(t, http.MethodPost, projectBan, admin, api.BanBody, http.StatusCreated, `"kind":"project"`)
	f.Want(t, http.MethodPost, projectBan, admin, api.BanBody, http.StatusConflict, "already-banned")

	// Each list is its scope's, and the project doesn't learn who banned it.
	platform := f.Want(t, http.MethodGet, "/bans", admin, "", http.StatusOK, "member@example.com").Body.String()
	if strings.Contains(platform, "user@example.com") || !strings.Contains(platform, f.App.ID.String()) {
		t.Errorf("platform bans: %s", platform)
	}
	f.Want(t, http.MethodGet, "/bans", ownerToken, "", http.StatusForbidden, "insufficient-role")
	inProject := f.Want(t, http.MethodGet, "/projects/"+f.App.ID.String()+"/bans", ownerToken, "", http.StatusOK, "user@example.com").Body.String()
	if strings.Contains(inProject, "member@example.com") || strings.Contains(inProject, `"kind":"project"`) {
		t.Errorf("project bans: %s", inProject)
	}
	f.Want(t, http.MethodGet, projectBan, ownerToken, "", http.StatusOK, `"banned_by":null`)
	if rec := f.Do(t, http.MethodGet, projectBan, admin, ""); strings.Contains(rec.Body.String(), `"banned_by":null`) {
		t.Errorf("an admin has to see who: %s", rec.Body.String())
	}
	f.Want(t, http.MethodDelete, projectBan, ownerToken, "", http.StatusForbidden, "insufficient-role")
	f.Want(t, http.MethodDelete, f.UserBan(user.ID), admin, "", http.StatusForbidden, "insufficient-role")
	f.Want(t, http.MethodDelete, f.UserBan(user.ID), ownerToken, "", http.StatusNoContent, "")
	f.Want(t, http.MethodDelete, f.UserBan(user.ID), ownerToken, "", http.StatusNotFound, "not-found")

}

// The platform's log has the admin; the project's only what happened.
func TestAuditLogOfABanRealDB(t *testing.T) {
	f := api.New(t)
	owner, ownerToken := f.SignUp(t, "owner@example.com")
	f.GiveProject(t, owner)
	adminActor, admin := f.PlatformAdmin(t, "admin@example.com", models.PlatformRoleAdmin)
	adminID := adminActor.ID
	f.Want(t, http.MethodPost, "/projects/"+f.App.ID.String()+"/ban", admin, api.BanBody, http.StatusCreated, "")
	path := "/projects/" + f.App.ID.String() + "/audit-log"
	seen := f.AuditLog(t, path+"?action=project.banned", ownerToken).Items
	if len(seen) != 1 || seen[0].ActorID != nil || seen[0].ActorKind != models.AuditActorSystem || seen[0].IP != nil || seen[0].UserAgent != nil {
		t.Errorf("the project's log tells who: %+v", seen)
	}
	if asked := f.AuditLog(t, path+"?actor_id="+adminID.String(), ownerToken).Items; len(asked) != 0 {
		t.Errorf("asking for the admin finds them: %+v", asked)
	}
	full := f.AuditLog(t, "/audit-log?action=project.banned", admin).Items
	if len(full) != 1 || full[0].ActorID == nil || *full[0].ActorID != adminID {
		t.Errorf("the platform's log: %+v", full)
	}
	if kept := f.Scalar(t, `SELECT string_agg(a::text, ' ') FROM audit_log a`); strings.Contains(kept, "Broke the rules") {
		t.Error("the audit log has the reason, which is free text about a person")
	}
}

func TestBannedUserRealDB(t *testing.T) {
	f := api.New(t)
	project := &f.App.ID
	owner, ownerToken := f.SignUp(t, "owner@example.com")
	f.GiveProject(t, owner)
	f.Register(t, "user@example.com", api.Password, project)
	user := f.ActorByEmail(t, "user@example.com", project)
	api.Must(t, "verify", f.DB.UpdateActorVerifiedAt(t.Context(), db.UpdateActorVerifiedAtParams{ActorID: user.ID, VerifiedAt: new(time.Now())}))
	f.Provider.As("google-user", "user@example.com")
	api.DecodeTokens(t, f.OauthSignIn(t, project), http.StatusCreated)
	session := api.DecodeTokens(t, f.Login(t, "user@example.com", api.Password, project), http.StatusOK)

	f.Want(t, http.MethodPost, f.UserBan(user.ID), ownerToken, api.BanBody, http.StatusCreated, "")
	sent := wantMail(t, f, models.AccountBanned, "user@example.com", "contact@idx.test")
	if sent.Scope != f.App.Name || sent.Reason != "Broke the rules." || sent.Platform {
		t.Errorf("mail: %+v", sent)
	}

	// Sessions end at once, for good.
	f.Want(t, http.MethodGet, "/auth/introspect", session.AccessToken, "", http.StatusUnauthorized, "token-revoked")
	refresh := func(token string) *httptest.ResponseRecorder {
		return f.Do(t, http.MethodPost, "/auth/refresh", "", "", "Refresh-Token", token)
	}
	api.WantProblem(t, refresh(session.RefreshToken), http.StatusUnauthorized, "token-revoked")
	// Every way in is refused, and only to who proves the account.
	wantBanned(t, f.Login(t, "user@example.com", api.Password, project), "contact@idx.test")
	wantBanned(t, f.OauthSignIn(t, project), "contact@idx.test")
	api.WantProblem(t, f.Login(t, "user@example.com", "Wr0ngPassword!", project), http.StatusUnauthorized, "invalid-credentials")
	f.Exec(`UPDATE projects SET support_email = 'help@app.example' WHERE id = $1`, f.App.ID)
	wantBanned(t, f.Login(t, "user@example.com", api.Password, project), "help@app.example")
	refused := f.AuditLog(t, "/projects/"+f.App.ID.String()+"/audit-log?action=user.login&target_id="+user.ID.String(), ownerToken).Items
	if len(refused) == 0 || refused[0].Outcome != models.AuditFailure || !strings.Contains(string(*refused[0].After), `"banned"`) {
		t.Errorf("a refused sign-in has to show: %+v", refused)
	}

	// Another scope isn't theirs to close.
	api.DecodeTokens(t, oauthOrRegister(t, f, "user@example.com"), http.StatusOK)

	nextSecond()
	f.Want(t, http.MethodDelete, f.UserBan(user.ID), ownerToken, "", http.StatusNoContent, "")
	wantMail(t, f, models.AccountUnbanned, "user@example.com", "help@app.example")
	if n := f.Scalar(t, `SELECT COUNT(*)::text FROM ban_identities`); n != "0" {
		t.Errorf("lifting the ban kept %s hashes", n)
	}
	f.Want(t, http.MethodGet, "/auth/introspect", session.AccessToken, "", http.StatusUnauthorized, "token-revoked")
	api.WantProblem(t, refresh(session.RefreshToken), http.StatusUnauthorized, "token-revoked")
	nextSecond()
	again := api.DecodeTokens(t, f.Login(t, "user@example.com", api.Password, project), http.StatusOK)
	f.Want(t, http.MethodGet, "/auth/introspect", again.AccessToken, "", http.StatusOK, "user@example.com")
	api.DecodeTokens(t, refresh(again.RefreshToken), http.StatusOK)
}

// oauthOrRegister makes a platform account with the email and signs in.
func oauthOrRegister(t *testing.T, f *api.API, email string) *httptest.ResponseRecorder {
	t.Helper()
	f.Register(t, email, api.Password, nil)
	return f.Login(t, email, api.Password, nil)
}

// A login, a sign-up or a refresh that read the database before the ban
// committed gets its tokens after. They must be dead.
func TestBanBeatsWhatRacedItRealDB(t *testing.T) {
	f := api.New(t)
	project := &f.App.ID
	for name, c := range map[string]struct {
		insert string
		target func(user *models.Actor) uuid.UUID
	}{
		"ban of the user":    {`INSERT INTO bans (kind, project_id, actor_id, reason, banned_by) SELECT 'user', project_id, id, 'x', id FROM actors WHERE id = $1`, func(u *models.Actor) uuid.UUID { return u.ID }},
		"ban of the project": {`INSERT INTO bans (kind, project_id, reason, banned_by) SELECT 'project', id, 'x', owner_id FROM projects WHERE id = $1`, func(*models.Actor) uuid.UUID { return f.App.ID }},
	} {
		t.Run(name, func(t *testing.T) {
			f.Exec(`DELETE FROM bans`)
			email := "racer-" + uuid.New().String()[:8] + "@example.com"
			f.Register(t, email, api.Password, project)
			before := api.DecodeTokens(t, f.Login(t, email, api.Password, project), http.StatusOK)

			tx, err := f.Pool.Begin(t.Context())
			api.Must(t, "begin", err)
			defer func() { _ = tx.Rollback(context.Background()) }()
			_, err = tx.Exec(t.Context(), c.insert, c.target(f.ActorByEmail(t, email, project)))
			api.Must(t, "ban", err)
			nextSecond() // the ban's own time is well before the tokens'
			raced := []models.UserTokensOutput{
				api.DecodeTokens(t, f.Login(t, email, api.Password, project), http.StatusOK),
				api.DecodeTokens(t, f.Do(t, http.MethodPost, "/auth/refresh", "", "", "Refresh-Token", before.RefreshToken), http.StatusOK),
			}
			api.Must(t, "commit", tx.Commit(t.Context()))

			dead := func(when string) {
				t.Helper()
				for _, tokens := range raced {
					rec := f.Do(t, http.MethodGet, "/auth/introspect", tokens.AccessToken, "")
					again := f.Do(t, http.MethodPost, "/auth/refresh", "", "", "Refresh-Token", tokens.RefreshToken)
					if rec.Code != http.StatusUnauthorized || again.Code != http.StatusUnauthorized {
						t.Errorf("%s: the session answers %d and refreshes with %d", when, rec.Code, again.Code)
					}
				}
			}
			dead("banned")
			nextSecond()
			f.Exec(`UPDATE bans SET lifted_at = NOW()`)
			dead("lifted")
		})
	}
}

func TestBanEvasionRealDB(t *testing.T) {
	f := api.New(t)
	project := &f.App.ID
	owner, ownerToken := f.SignUp(t, "owner@example.com")
	f.GiveProject(t, owner)
	f.Exec(`INSERT INTO actors (project_id, auth_method, email, type, verified_at) VALUES ($1, 'google', 'bad@example.com', 'human', NOW())`, f.App.ID)
	bad := f.ActorByEmail(t, "bad@example.com", project)
	f.Exec(`INSERT INTO actor_external_identities (actor_id, provider, subject, email) VALUES ($1, 'google', 'g-bad', 'other@example.com')`, bad.ID)
	// They had another address yesterday, and are changing this one now.
	f.Exec(`INSERT INTO email_change_requests (actor_id, old_email, new_email, old_token_hash, new_token_hash, expires_at, completed_at)
		VALUES ($1, 'earlier@example.com', 'bad@example.com', 'a', 'b', NOW() + INTERVAL '1 hour', NOW())`, bad.ID)
	f.Exec(`INSERT INTO email_change_requests (actor_id, old_email, new_email, old_token_hash, new_token_hash, expires_at)
		VALUES ($1, 'bad@example.com', 'later@example.com', 'c', 'd', NOW() + INTERVAL '1 hour')`, bad.ID)
	f.Want(t, http.MethodPost, f.UserBan(bad.ID), ownerToken, api.BanBody, http.StatusCreated, "")
	if n := f.Scalar(t, `SELECT COUNT(*)::text FROM email_change_requests WHERE completed_at IS NULL`); n != "0" {
		t.Error("the change of email could still be confirmed")
	}
	if got := f.Scalar(t, `SELECT string_agg(hash, ' ') FROM ban_identities`); strings.Contains(got, "@") || strings.Contains(got, "g-bad") {
		t.Errorf("stored in the clear: %s", got)
	}

	// The account goes, and comes to nothing.
	f.Exec(`UPDATE actors SET deactivated_at = NOW() - INTERVAL '31 days' WHERE id = $1`, bad.ID)
	// Something they managed to link after the ban goes in the hashes too.
	f.Exec(`INSERT INTO actor_external_identities (actor_id, provider, subject, email) VALUES ($1, 'github', 'gh-bad', 'hub@example.com')`, bad.ID)
	f.RunJob(t, "purge_deactivated_actors")
	if f.CountHumans(t, "bad@example.com", project) != 0 {
		t.Fatal("a ban must not hold back the purge")
	}

	// A password sign-up tells a stranger no more than a taken email does.
	f.Register(t, "taken@example.com", api.Password, project)
	taken := f.Do(t, http.MethodPost, "/auth/register"+api.ScopeQuery(project), "", api.SignUpBody("taken@example.com", "[]"))
	for _, email := range []string{"bad@example.com", " BAD@Example.com ", "earlier@example.com", "other@example.com", "hub@example.com"} {
		rec := f.Do(t, http.MethodPost, "/auth/register"+api.ScopeQuery(project), "", api.SignUpBody(strings.TrimSpace(email), "[]"))
		if rec.Code != http.StatusConflict || rec.Body.String() != taken.Body.String() {
			t.Errorf("%s: %d %s, while a taken one gets %s", email, rec.Code, rec.Body.String(), taken.Body.String())
		}
	}
	// A provider proves who they are, so they are told.
	for sub, email := range map[string]string{"g-bad": "fresh@example.com", "g-new": "Bad@example.com"} {
		f.Provider.As(sub, email)
		wantBanned(t, f.OauthSignIn(t, project), "contact@idx.test")
	}
	f.Provider.AsUnverified("g-liar", "bad@example.com")
	api.WantProblem(t, f.OauthSignIn(t, project), http.StatusUnauthorized, "oauth-email-unverified")
	// Nor through an account they have under another email.
	f.Register(t, "friend@example.com", api.Password, project)
	friend := f.ActorByEmail(t, "friend@example.com", project)
	api.Must(t, "verify", f.DB.UpdateActorVerifiedAt(t.Context(), db.UpdateActorVerifiedAtParams{ActorID: friend.ID, VerifiedAt: new(time.Now())}))
	f.Provider.As("g-bad", "friend@example.com")
	wantBanned(t, f.OauthSignIn(t, project), "contact@idx.test")
	friendToken := api.DecodeTokens(t, f.Login(t, "friend@example.com", api.Password, project), http.StatusOK).AccessToken
	wantBanned(t, f.LinkCallback(t, "google", friendToken, f.LinkState(t, friendToken)), "contact@idx.test")
	f.Exec(`INSERT INTO email_change_requests (actor_id, old_email, new_email, old_token_hash, new_token_hash, expires_at, old_confirmed_at)
		VALUES ($1, 'friend@example.com', 'bad@example.com', 'e', encode(digest('raw', 'sha256'), 'hex'), NOW() + INTERVAL '1 hour', NOW())`, friend.ID)
	f.Want(t, http.MethodPost, "/auth/change-email:confirm", "", `{"token":"raw"}`, http.StatusConflict, "email-taken-for-scope")
	// Nor made by the project's own servers.
	f.Want(t, http.MethodPost, "/projects/"+f.App.ID.String()+"/actors", ownerToken, `{"auth_method":"password","type":"human","email":"bad@example.com"}`, http.StatusConflict, "email-taken-for-scope")

	// The ban is of this project only.
	f.Register(t, "bad@example.com", api.Password, nil)

	// The admins find whose ban it is by the email, though the account is gone.
	bans := "/projects/" + f.App.ID.String() + "/bans?email="
	f.Want(t, http.MethodGet, bans+"Bad@example.com", ownerToken, "", http.StatusOK, bad.ID.String())
	f.Want(t, http.MethodGet, bans+"nobody@example.com", ownerToken, "", http.StatusOK, `"items":[]`)
	mail(t, f)
	f.Want(t, http.MethodDelete, f.UserBan(bad.ID), ownerToken, "", http.StatusNoContent, "")
	if sent := mail(t, f); len(sent) != 0 {
		t.Errorf("there's no address left to write to: %+v", sent)
	}
	f.Register(t, "bad@example.com", api.Password, project)
}

func TestBannedProjectRealDB(t *testing.T) {
	f := api.New(t)
	project := &f.App.ID
	owner, ownerToken := f.SignUp(t, "owner@example.com")
	f.GiveProject(t, owner)
	f.Exec(`UPDATE projects SET show_on_profile = TRUE WHERE id = $1`, f.App.ID)
	f.Exec(`INSERT INTO profiles (actor_id, handle, visibility, profile, schema_version, outdated) VALUES ($1, 'owner', 'public', '{}', 1, false)`, owner.ID)
	_, admin := f.PlatformAdmin(t, "admin@example.com", models.PlatformRoleAdmin)
	f.Register(t, "user@example.com", api.Password, project)
	f.Register(t, "banned@example.com", api.Password, project)
	session := api.DecodeTokens(t, f.Login(t, "user@example.com", api.Password, project), http.StatusOK)
	key := f.APIKey(t, ownerToken, f.App.ID)
	keyWorks := func() bool {
		return f.Do(t, http.MethodGet, "/auth/introspect", "", "", "X-API-KEY", key).Code == http.StatusOK
	}
	listed := func() bool {
		return strings.Contains(f.Do(t, http.MethodGet, "/directory/projects", "", "").Body.String(), f.App.ID.String())
	}
	shown := func() bool {
		return strings.Contains(f.Do(t, http.MethodGet, "/profiles/by-handle/owner/projects", "", "").Body.String(), f.App.ID.String())
	}
	if !keyWorks() || !listed() || !shown() {
		t.Fatalf("before the ban: key %v, listed %v, shown %v", keyWorks(), listed(), shown())
	}
	path := "/projects/" + f.App.ID.String() + "/ban"
	f.Want(t, http.MethodPost, path, admin, api.BanBody, http.StatusCreated, "")
	wantMail(t, f, models.ProjectBanned, "owner@example.com", "contact@idx.test")
	f.Want(t, http.MethodGet, "/me/notifications?kind=project_banned", ownerToken, "", http.StatusOK, `"reason":"Broke the rules."`)
	if keyWorks() || listed() || shown() {
		t.Errorf("banned: key %v, listed %v, shown %v", keyWorks(), listed(), shown())
	}
	f.Want(t, http.MethodGet, "/directory/projects/"+f.App.ID.String(), "", "", http.StatusNotFound, "not-found")
	if n := f.Scalar(t, `SELECT COUNT(*)::text FROM active_humans WHERE project_id = $1`, f.App.ID); n != "0" {
		t.Errorf("%s people of a banned project still get notices", n)
	}

	refused := func(what string, rec *httptest.ResponseRecorder, withToken bool) string {
		t.Helper()
		p := api.DecodeAs[api.OverdueProblem](t, rec, http.StatusForbidden)
		if !strings.HasSuffix(p.Type, "/project-banned") || (p.Token != "") != withToken {
			t.Fatalf("%s: %s", what, rec.Body.String())
		}
		return p.Token
	}
	f.Want(t, http.MethodGet, "/auth/introspect", session.AccessToken, "", http.StatusUnauthorized, "token-revoked")
	api.WantProblem(t, f.Do(t, http.MethodPost, "/auth/refresh", "", "", "Refresh-Token", session.RefreshToken), http.StatusUnauthorized, "token-revoked")
	refused("sign-up", f.Do(t, http.MethodPost, "/auth/register"+api.ScopeQuery(project), "", api.SignUpBody("new@example.com", "[]")), false)
	f.Provider.As("newcomer", "newcomer@example.com")
	refused("social sign-up", f.OauthSignIn(t, project), false)
	// Its people take their data and leave, though their sessions are over.
	leaving := refused("login", f.Login(t, "user@example.com", api.Password, project), true)
	f.Want(t, http.MethodGet, "/me/export", leaving, "", http.StatusOK, "user@example.com")
	f.Want(t, http.MethodGet, "/me/notifications", leaving, "", http.StatusUnauthorized, "invalid-token")
	f.Want(t, http.MethodPost, "/auth/deactivate", leaving, `{}`, http.StatusNoContent, "")
	// But not who was banned from it, not even with a token from before.
	early := refused("login", f.Login(t, "banned@example.com", api.Password, project), true)
	f.Want(t, http.MethodPost, f.UserBan(f.ActorByEmail(t, "banned@example.com", project).ID), ownerToken, api.BanBody, http.StatusCreated, "")
	f.Want(t, http.MethodGet, "/me/export", early, "", http.StatusUnauthorized, "")
	wantBanned(t, f.Login(t, "banned@example.com", api.Password, project), "contact@idx.test")
	// Its owner isn't banned.
	f.Want(t, http.MethodGet, "/projects/"+f.App.ID.String(), ownerToken, "", http.StatusOK, f.App.Name)

	mail(t, f)
	f.Want(t, http.MethodDelete, path, admin, "", http.StatusNoContent, "")
	wantMail(t, f, models.ProjectUnbanned, "owner@example.com", "contact@idx.test")
	if !keyWorks() || !listed() || !shown() {
		t.Errorf("lifted: key %v, listed %v, shown %v", keyWorks(), listed(), shown())
	}
	f.Want(t, http.MethodGet, "/auth/introspect", session.AccessToken, "", http.StatusUnauthorized, "token-revoked")
	api.DecodeTokens(t, f.Login(t, "user@example.com", api.Password, project), http.StatusOK) // and the account is back
}

// The personal projects of a banned owner close, and their organizations'
// don't. What they offered or were offered is settled.
func TestBannedOwnerRealDB(t *testing.T) {
	f := api.New(t)
	f.PublishAgreement(t, 1, time.Now().Add(-time.Hour))
	owner, ownerToken := f.SignUp(t, "owner@example.com")
	other, otherToken := f.SignUp(t, "other@example.com")
	_, admin := f.PlatformAdmin(t, "admin@example.com", models.PlatformRoleAdmin)
	personal := api.DecodeAs[models.Project](t, f.CreateProject(t, ownerToken, "personal", ""), http.StatusCreated)
	offered := api.DecodeAs[models.Project](t, f.CreateProject(t, ownerToken, "offered", ""), http.StatusCreated)
	theirs := api.DecodeAs[models.Project](t, f.CreateProject(t, otherToken, "theirs", ""), http.StatusCreated)
	org := f.As(ownerToken).Call(http.MethodPost, "/organizations", api.Object{"name": "someorg", "slug": "someorg"}).Read[models.Organization](http.StatusCreated)
	api.Must(t, "admin", f.DB.AddOrganizationMember(t.Context(), db.AddOrganizationMemberParams{OrganizationID: org.ID, ActorID: other.ID, Role: models.OrganizationRoleAdmin}))
	inOrg := api.DecodeAs[models.Project](t, f.CreateProject(t, ownerToken, "inorg", `,"organization_id":"`+org.ID.String()+`"`), http.StatusCreated)
	for _, p := range []uuid.UUID{personal.ID, inOrg.ID} {
		f.Register(t, "user@example.com", api.Password, &p)
	}
	keys := map[string]string{"personal": f.APIKey(t, ownerToken, personal.ID), "their own, for the organization's": f.APIKey(t, ownerToken, inOrg.ID), "a colleague's": f.APIKey(t, otherToken, inOrg.ID)}

	f.RequireLegal()
	transfer := func(project uuid.UUID, token string, to uuid.UUID) *httptest.ResponseRecorder {
		return f.Do(t, http.MethodPost, "/projects/"+project.String()+":transfer", token, `{"target_actor_id":"`+to.String()+`"}`)
	}
	api.WantProblem(t, transfer(offered.ID, ownerToken, other.ID), http.StatusOK, `"status":"pending"`)
	api.WantProblem(t, transfer(theirs.ID, otherToken, owner.ID), http.StatusOK, `"status":"pending"`)
	f.Want(t, http.MethodPost, "/organizations/"+org.ID.String()+":transfer-ownership", ownerToken, `{"new_owner_id":"`+other.ID.String()+`"}`, http.StatusOK, `"status":"pending"`)
	invite := api.DecodeAs[models.Invitation](t, f.Do(t, http.MethodPost, "/projects/"+personal.ID.String()+"/invitations", ownerToken, `{"email":"other@example.com","role":"admin"}`), http.StatusCreated)
	received := api.DecodeAs[models.Invitation](t, f.Do(t, http.MethodPost, "/projects/"+theirs.ID.String()+"/invitations", otherToken, `{"email":"owner@example.com","role":"admin"}`), http.StatusCreated)

	f.Want(t, http.MethodPost, actorBan(owner.ID), admin, api.BanBody, http.StatusCreated, "")
	if sent := wantMail(t, f, models.AccountBanned, "owner@example.com", "contact@idx.test"); !sent.Platform || sent.Scope != "IdentityX" {
		t.Errorf("mail: %+v", sent)
	}
	f.Want(t, http.MethodGet, "/projects", ownerToken, "", http.StatusUnauthorized, "token-revoked")
	// They can't accept a document either, so their being late must not close
	// what the ban leaves open.
	api.WantProblem(t, f.Login(t, "user@example.com", api.Password, &personal.ID), http.StatusForbidden, "project-banned")
	api.DecodeTokens(t, f.Login(t, "user@example.com", api.Password, &inOrg.ID), http.StatusOK)
	directory := f.Do(t, http.MethodGet, "/directory/projects", "", "").Body.String()
	if strings.Contains(directory, personal.ID.String()) || !strings.Contains(directory, inOrg.ID.String()) {
		t.Errorf("directory: %s", directory)
	}
	for name, raw := range keys {
		works := f.Do(t, http.MethodGet, "/auth/introspect", "", "", "X-API-KEY", raw).Code == http.StatusOK
		if works != (name != "personal") {
			t.Errorf("the key %s works: %v", name, works)
		}
	}

	status := func(id uuid.UUID, column string) string {
		return f.Scalar(t, `SELECT status FROM ownership_transfers WHERE `+column+` = $1 ORDER BY id DESC LIMIT 1`, id)
	}
	if status(offered.ID, "project_id") != "cancelled" || status(theirs.ID, "project_id") != "cancelled" || status(org.ID, "organization_id") != "pending" {
		t.Error("their own project and what they were offered stay; the organization can still go")
	}
	if got := f.Scalar(t, `SELECT status FROM invitations WHERE id = $1`, invite.ID); got != "revoked" {
		t.Errorf("what they sent is %s", got)
	}
	// Its project would learn of the ban from it.
	if got := f.Scalar(t, `SELECT status FROM invitations WHERE id = $1`, received.ID); got != "pending" {
		t.Errorf("what they got is %s", got)
	}
	api.WantProblem(t, transfer(theirs.ID, otherToken, owner.ID), http.StatusConflict, "owner-unavailable")
	api.WantProblem(t, f.Do(t, http.MethodPost, "/projects/"+theirs.ID.String()+":transfer", otherToken, `{"target_organization_id":"`+org.ID.String()+`"}`), http.StatusConflict, "owner-unavailable")
	api.WantProblem(t, f.CreateProject(t, otherToken, "newinorg", `,"organization_id":"`+org.ID.String()+`"`), http.StatusConflict, "owner-unavailable")

	// The colleague still takes the organization over.
	var pending struct {
		Items []models.OwnershipTransfer `json:"items"`
	}
	api.Must(t, "decode", json.Unmarshal(f.Want(t, http.MethodGet, "/me/transfers", otherToken, "", http.StatusOK, org.Name).Body.Bytes(), &pending))
	f.Want(t, http.MethodPost, "/transfers/"+pending.Items[0].ID.String()+":accept", otherToken, `{"agreement_version":"1.0"}`, http.StatusOK, `"status":"accepted"`)

	f.LegalDocuments.Required = false
	api.WantProblem(t, transfer(theirs.ID, otherToken, owner.ID), http.StatusConflict, "owner-unavailable")
	f.Want(t, http.MethodDelete, actorBan(owner.ID), admin, "", http.StatusNoContent, "")
	api.DecodeTokens(t, f.Login(t, "user@example.com", api.Password, &personal.ID), http.StatusOK)
	if status(offered.ID, "project_id") != "cancelled" {
		t.Error("lifting the ban brings no offer back")
	}
}

func TestWarningsRealDB(t *testing.T) {
	f := api.New(t)
	owner, ownerToken := f.SignUp(t, "owner@example.com")
	api.Must(t, "hand over", f.DB.TransferOrganizationOwnership(t.Context(), db.TransferOrganizationOwnershipParams{OwnerID: owner.ID, ID: *f.App.OrganizationID}))
	_, admin := f.PlatformAdmin(t, "admin@example.com", models.PlatformRoleAdmin)
	_, stranger := f.SignUp(t, "stranger@example.com")
	path := "/projects/" + f.App.ID.String() + "/warnings"

	f.Want(t, http.MethodPost, path, admin, `{"reason":"No terms."}`, http.StatusCreated, `"deadline":null`)
	if sent := wantMail(t, f, models.ProjectWarned, "owner@example.com", "contact@idx.test"); sent.Deadline != nil {
		t.Errorf("mail: %+v", sent)
	}
	f.Want(t, http.MethodPost, path, admin, `{"reason":"No terms.","deadline":"2020-01-01T00:00:00Z"}`, http.StatusBadRequest, "deadline must be in the future")
	at := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Second)
	f.Want(t, http.MethodPost, path, admin, `{"reason":"Still none.","deadline":"`+at.Format(time.RFC3339)+`"}`, http.StatusCreated, `"reason":"Still none."`)
	if sent := wantMail(t, f, models.ProjectWarned, "owner@example.com", "contact@idx.test"); sent.Deadline == nil || !sent.Deadline.Equal(at) {
		t.Errorf("mail: %+v", sent)
	}
	f.Want(t, http.MethodGet, "/me/notifications?kind=project_warning", ownerToken, "", http.StatusOK, `"unread_count":2`)
	f.Want(t, http.MethodGet, path, ownerToken, "", http.StatusOK, `"warned_by":null`)
	if body := f.Want(t, http.MethodGet, path, admin, "", http.StatusOK, "Still none.").Body.String(); strings.Contains(body, `"warned_by":null`) {
		t.Errorf("an admin has to see who: %s", body)
	}
	f.Want(t, http.MethodGet, path, stranger, "", http.StatusForbidden, "insufficient-role")
	// A warning closes nothing.
	f.Register(t, "user@example.com", api.Password, &f.App.ID)
}
