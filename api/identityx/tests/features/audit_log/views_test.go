package audit_log_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/internal/features/audit_log"
	"IdentityX/internal/testsetup/api"
	"IdentityX/models"

	kitaudit "github.com/TrieOH/ts/kit/audit"
	libjobs "github.com/TrieOH/ts/kit/jobs"
)

type fixture struct{ *api.API }

// platform makes somebody part of the platform's team.
func (f fixture) platform(who *api.Person, role models.PlatformRole) {
	f.T.Helper()
	_, err := f.DB.GivePlatformRole(f.T.Context(), db.GivePlatformRoleParams{ActorID: who.ID, Role: role})
	api.Must(f.T, "role", err)
}

// inProject and inOrg add somebody without an invitation, which would be in the
// log.
func (f fixture) inProject(project *models.Project, who *api.Person, role models.ProjectRole) {
	f.T.Helper()
	f.Exec(`INSERT INTO project_members (project_id, actor_id, role) VALUES ($1, $2, $3)`, project.ID, who.ID, role)
}

func (f fixture) inOrg(org *models.Organization, who *api.Person, role models.OrganizationRole) {
	f.T.Helper()
	f.Exec(`INSERT INTO org_members (organization_id, actor_id, role) VALUES ($1, $2, $3)`, org.ID, who.ID, role)
}

// login records a login, as authn does.
func (f fixture) login(who *api.Person) {
	f.T.Helper()
	f.Authn.Audit.Observe(f.T.Context(), audit_log.ByUser(models.AuditUserLogin, who.Actor))
}

// sees is what somebody sees in a view, the last first.
func (f fixture) sees(who *api.Person, path string) []models.AuditEntry {
	f.T.Helper()
	return who.Call(http.MethodGet, path, nil).Read[models.AuditEntryList](http.StatusOK).Items
}

func (f fixture) want(who *api.Person, path string, want ...models.AuditAction) []models.AuditEntry {
	f.T.Helper()
	got := f.sees(who, path)
	if !slices.Equal(actions(got), want) {
		f.T.Fatalf("GET %s: %v, want %v", path, actions(got), want)
	}
	return got
}

func actions(entries []models.AuditEntry) []models.AuditAction {
	out := make([]models.AuditAction, 0, len(entries))
	for i := range entries {
		out = append(out, entries[i].Action)
	}
	return out
}

func TestWhoSeesEachView(t *testing.T) {
	f := fixture{api.New(t)}
	owner := f.Person("owner@example.com")
	org := f.Org(owner, "acme")
	project := f.Project(owner, org, "acmeapp")
	orgAdmin, orgMember := f.Person("orgadmin@example.com"), f.Person("orgmember@example.com")
	f.inOrg(org, orgAdmin, models.OrganizationRoleAdmin)
	f.inOrg(org, orgMember, models.OrganizationRoleMember)
	projAdmin, projMember := f.Person("projadmin@example.com"), f.Person("projmember@example.com")
	f.inProject(project, projAdmin, models.ProjectRoleAdmin)
	f.inProject(project, projMember, models.ProjectRoleMember)
	admin, support := f.Person("admin@example.com"), f.Person("support@example.com")
	f.platform(admin, models.PlatformRoleAdmin)
	f.platform(support, models.PlatformRoleSupport)

	const ok, unauthorized, denied, hidden = http.StatusOK, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound
	for _, tc := range []struct {
		who                    string
		person                 *api.Person
		platform, org, project int
	}{
		{"platform admin", admin, ok, hidden, denied},
		{"platform support", support, denied, hidden, denied},
		{"org owner", owner, denied, ok, ok},
		{"org admin", orgAdmin, denied, ok, ok},
		{"org member", orgMember, denied, denied, denied},
		{"project admin", projAdmin, denied, hidden, ok},
		{"project member", projMember, denied, hidden, denied},
		{"outsider", f.Person("outsider@example.com"), denied, hidden, denied},
		{"the project's end user", f.User(project.ID, "enduser@example.com"), unauthorized, unauthorized, denied},
	} {
		for path, want := range map[string]int{
			"/audit-log": tc.platform, api.OrgPath(org, "/audit-log"): tc.org, api.ProjectPath(project, "/audit-log"): tc.project, "/me/audit-log": ok,
		} {
			if got := tc.person.Call(http.MethodGet, path, nil).Status; got != want {
				t.Errorf("%s gets %d from %s, want %d", tc.who, got, path, want)
			}
		}
	}
}

func TestViewsShowOnlyTheirScope(t *testing.T) {
	f := fixture{api.New(t)}
	owner, other, member := f.Person("owner@example.com"), f.Person("other@example.com"), f.Person("member@example.com")
	org := f.Org(owner, "acme")
	project, elsewhere := f.Project(owner, org, "acmeapp"), f.Project(other, nil, "elsewhere")
	f.inProject(project, member, models.ProjectRoleMember)
	f.inProject(elsewhere, member, models.ProjectRoleAdmin)
	endUser := f.User(project.ID, "enduser@example.com")

	// The member signs in to IdentityX, works on another project, has a
	// project of their own; the end user signs in to the project.
	f.login(member)
	member.Call(http.MethodPatch, api.ProjectPath(elsewhere, ""), api.Object{"name": "Renamed"}).Is(http.StatusOK)
	f.Project(member, nil, "ownthing")
	f.login(endUser)
	f.Authn.Audit.FailedIf(t.Context(), errs.ErrInvalidCredentials, audit_log.Event{Action: models.AuditUserLogin, Target: &member.ID})
	// Somebody acts on the member: their own view must not show who.
	owner.Call(http.MethodPatch, api.ProjectPath(project, "/members/"+member.ID.String()), api.Object{"role": models.ProjectRoleAdmin}).Is(http.StatusOK)

	const roleChanged, login, projectCreated, orgCreated = models.AuditProjectMemberRoleChanged, models.AuditUserLogin, models.AuditProjectCreated, models.AuditOrganizationCreated
	path := api.ProjectPath(project, "/audit-log")
	seen := f.want(owner, path, roleChanged, login, projectCreated)
	if l := seen[1]; *l.ActorID != endUser.ID || l.OrganizationID == nil || *l.OrganizationID != org.ID {
		t.Errorf("login = %+v", l)
	}
	f.want(owner, path+"?actor_id="+member.ID.String()) // what they did in it is nothing
	f.want(owner, api.OrgPath(org, "/audit-log"), roleChanged, login, projectCreated, orgCreated)

	mine := f.want(member, "/me/audit-log", login, projectCreated, models.AuditProjectUpdated, login)
	if mine[0].Outcome != models.AuditFailure || mine[0].ActorID != nil {
		t.Errorf("the failed login must show, with nobody behind it: %+v", mine[0])
	}
	for i := range mine {
		if e := &mine[i]; e.ActorID != nil && *e.ActorID != member.ID {
			t.Errorf("somebody else's entry in the member's view: %+v", e)
		}
	}
	export := member.Call(http.MethodGet, "/me/export", nil).Read[models.AccountDataExport](http.StatusOK)
	if !slices.Equal(actions(export.AuditLog), actions(mine)) {
		t.Errorf("exported %v, the view has %v", actions(export.AuditLog), actions(mine))
	}

	admin := f.Person("admin@example.com")
	f.platform(admin, models.PlatformRoleAdmin)
	if got := actions(f.sees(admin, "/audit-log")); slices.Contains(got, login) || !slices.Contains(got, projectCreated) {
		t.Errorf("without asking for more, the platform sees %v, want only the important", got)
	}
	for query, want := range map[string]int{
		"action=user.login": 3, // a routine one, but asked for
		"include_routine=true&project_id=" + elsewhere.ID.String(): 2,
		"include_routine=true&organization_id=" + org.ID.String():  4,
		"include_routine=true&user_id=" + member.ID.String():       5, // with what was done to them
	} {
		if got := actions(f.sees(admin, "/audit-log?"+query)); len(got) != want {
			t.Errorf("%s: %v, want %d", query, got, want)
		}
	}
}

func TestEntriesAreForgotten(t *testing.T) {
	f := fixture{api.New(t)}
	const day = 24 * time.Hour
	routine, important := audit_log.Cutoffs(time.Now())
	want := map[uuid.UUID]bool{}
	for _, e := range []struct {
		important, kept bool
		at              time.Time
	}{
		{false, true, routine.Add(day)},
		{false, false, routine.Add(-day)},
		{true, true, routine.Add(-day)},
		{true, true, important.Add(day)},
		{true, false, important.Add(-day)},
	} {
		id := uuid.New()
		api.Must(t, "write an entry", f.Authn.Audit.Insert(t.Context(), models.AuditEntry{
			ID: id, OccurredAt: e.at, Action: models.AuditUserLogin, Important: e.important,
			Outcome: models.AuditSuccess, ActorKind: models.AuditActorHuman, TargetType: models.AuditTargetUser,
		}))
		if e.kept {
			want[id] = true
		}
	}

	for range 2 { // it's safe to run again
		f.RunJob(t, "cleanup_audit_log")
	}
	left := f.Database.All[uuid.UUID](t, `SELECT id FROM audit_log WHERE action = $1`, models.AuditUserLogin)
	if len(left) != len(want) {
		t.Errorf("%d are left, want %d", len(left), len(want))
	}
	for _, id := range left {
		if !want[id] {
			t.Errorf("%s is still there", id)
		}
	}
}

func TestAnEntryIsWrittenOnceAndForGood(t *testing.T) {
	f := fixture{api.New(t)}
	entry := models.AuditEntry{
		ID: uuid.NewV7(), OccurredAt: time.Now(), Action: models.AuditUserLogin, Outcome: models.AuditSuccess,
		ActorKind: models.AuditActorHuman, TargetType: models.AuditTargetUser,
	}
	for range 2 {
		if got := f.Jobs.Run(t, kitaudit.AppendJob, entry); got != libjobs.Done {
			t.Fatalf("append: %s", got)
		}
	}
	if n := f.Database.Count(t, `audit_log WHERE id = $1`, entry.ID); n != 1 {
		t.Errorf("a retried job wrote %d entries", n)
	}
	_, err := f.Pool.Exec(t.Context(), `UPDATE audit_log SET outcome = 'failure'`)
	if err == nil || !strings.Contains(err.Error(), "append-only") {
		t.Errorf("an entry could be changed: %v", err)
	}
}
