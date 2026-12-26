package audit_log_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/features/api_keys"
	"IdentityX/internal/features/audit_log"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/jobs"
	"IdentityX/internal/keys"
	"IdentityX/internal/profileschemas"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testops"
	"IdentityX/internal/testseed"
	"IdentityX/models"

	kitaudit "github.com/TrieOH/ts/kit/audit"
	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/validator"
)

type fixture struct {
	*testseed.World

	views    *audit_log.Operations
	orgs     *organizations.Operations
	projects *projects.Operations
	apiKeys  *api_keys.Operations
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	validator.SetupValidator()
	return wire(testseed.New(t))
}

// wire builds the operations over a world.
func wire(w *testseed.World) *fixture {
	f := &fixture{World: w}
	keysMgr := keys.NewManager(w.DB, keys.Config{
		KeyLifetime: 168 * time.Hour, RefreshTTL: 7 * time.Hour, RotateInterval: time.Hour, Vault: testseed.Vault,
	})
	legal := testops.Legal(w)
	f.views = audit_log.New(audit_log.Deps{DB: w.DB, Authz: w.Authz})
	f.orgs = organizations.New(organizations.Deps{
		DB: w.DB, Schemas: profileschemas.NewStore(w.DB), Authz: w.Authz, Audit: w.Audit, Transfers: testops.Transfers(w, legal),
	})
	f.projects = projects.New(projects.Deps{
		Keys: keysMgr, DB: w.DB, Authz: w.Authz, Audit: w.Audit, Legal: legal, Transfers: testops.Transfers(w, legal),
	})
	f.apiKeys = api_keys.New(api_keys.Deps{HmacSecret: []byte("k"), DB: w.DB, Authz: w.Authz, Audit: w.Audit})
	return f
}

func must(t *testing.T, label string, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", label, err)
	}
}

func (f *fixture) user(name string, projectID *uuid.UUID) *models.Actor {
	return f.Actor(name+"@example.com", func(in *sqlc.RegisterActorParams) { in.ProjectID = projectID })
}

func (f *fixture) org(t *testing.T, owner *models.Actor, slug string) *models.Organization {
	t.Helper()
	ctx := testseed.As(owner)
	org, err := f.orgs.CreateOrganization(ctx, testseed.Caller(ctx), models.CreateOrganizationInput{Name: "Org " + slug, Slug: models.Handle(slug)})
	must(t, "create org", err)
	return org
}

func (f *fixture) project(t *testing.T, owner *models.Actor, orgID *uuid.UUID, slug string) *models.Project {
	t.Helper()
	ctx := testseed.As(owner)
	p, err := f.projects.CreateProject(ctx, testseed.Caller(ctx), models.CreateProjectInput{Name: "App " + slug, BrandSlug: models.BrandSlug(slug), OrganizationID: orgID})
	must(t, "create project", err)
	return p
}

func (f *fixture) mine(ctx context.Context) (*models.AuditEntryList, error) {
	return f.views.ListMyAuditLog(ctx, testseed.Caller(ctx), models.AuditFilter{})
}

// login records a login of a, as authn does.
func (f *fixture) login(t *testing.T, a *models.Actor) {
	t.Helper()
	f.Audit.Observe(t.Context(), audit.ByUser(models.AuditUserLogin, a))
}

// work runs a job as its carrier does.
func (f *fixture) work(t *testing.T, job libjobs.Job) error {
	t.Helper()
	env, err := libjobs.Encode(t.Context(), job)
	if err != nil {
		return err
	}
	return jobs.Registry(jobs.Deps{DB: f.DB, Audit: f.Audit, Hasher: testseed.Hasher, Jobs: f.NoQueue}).Dispatch(t.Context(), env)
}

func actions(l *models.AuditEntryList) []models.AuditAction {
	out := make([]models.AuditAction, 0, len(l.Items))
	for i := range l.Items {
		out = append(out, l.Items[i].Action)
	}
	return out
}

func find(t *testing.T, l *models.AuditEntryList, action models.AuditAction) models.AuditEntry {
	t.Helper()
	for i := range l.Items {
		if l.Items[i].Action == action {
			return l.Items[i]
		}
	}
	t.Fatalf("no %s in %v", action, actions(l))
	return models.AuditEntry{}
}

func TestViewAccessRealDB(t *testing.T) {
	f := newFixture(t)
	owner := f.user("owner", nil)
	org := f.org(t, owner, "acme")
	project := f.project(t, owner, &org.ID, "acmeapp")
	orgAdmin, orgMember := f.user("orgadmin", nil), f.user("orgmember", nil)
	f.OrgMember(org, orgAdmin, models.OrganizationRoleAdmin)
	f.OrgMember(org, orgMember, models.OrganizationRoleMember)
	projAdmin, projMember := f.user("projadmin", nil), f.user("projmember", nil)
	f.ProjectMember(project, projAdmin, models.ProjectRoleAdmin)
	f.ProjectMember(project, projMember, models.ProjectRoleMember)
	outsider, endUser := f.user("outsider", nil), f.user("enduser", &project.ID)
	admin, support := f.user("admin", nil), f.user("support", nil)
	f.PlatformRole(admin, models.PlatformRoleAdmin)
	f.PlatformRole(support, models.PlatformRoleSupport)

	denied, hidden := libauthz.ErrInsufficientRole, database.ErrNotFound
	for _, tc := range []struct {
		who                    string
		actor                  *models.Actor
		platform, org, project error
	}{
		{"platform admin", admin, nil, hidden, denied},
		{"platform support", support, denied, hidden, denied},
		{"org owner", owner, denied, nil, nil},
		{"org admin", orgAdmin, denied, nil, nil},
		{"org member", orgMember, denied, denied, denied},
		{"project admin", projAdmin, denied, hidden, nil},
		{"project member", projMember, denied, hidden, denied},
		{"outsider", outsider, denied, hidden, denied},
		{"the project's end user", endUser, denied, hidden, denied},
	} {
		t.Run(tc.who, func(t *testing.T) {
			ctx := testseed.As(tc.actor)
			_, err := f.views.ListPlatformAuditLog(ctx, models.ListPlatformAuditLogInput{})
			if !errors.Is(err, tc.platform) {
				t.Errorf("platform view: %v, want %v", err, tc.platform)
			}
			_, err = f.views.ListOrganizationAuditLog(ctx, org.ID, models.AuditFilter{})
			if !errors.Is(err, tc.org) {
				t.Errorf("organization view: %v, want %v", err, tc.org)
			}
			_, err = f.views.ListProjectAuditLog(ctx, project.ID, models.AuditFilter{})
			if !errors.Is(err, tc.project) {
				t.Errorf("project view: %v, want %v", err, tc.project)
			}
			_, err = f.mine(ctx)
			must(t, "own view", err)
		})
	}
}

func TestViewsShowOnlyTheirScopeRealDB(t *testing.T) {
	f := newFixture(t)
	owner, other := f.user("owner", nil), f.user("other", nil)
	org := f.org(t, owner, "acme")
	project := f.project(t, owner, &org.ID, "acmeapp")
	elsewhere := f.project(t, other, nil, "elsewhere")
	member := f.user("member", nil)
	f.ProjectMember(project, member, models.ProjectRoleMember)
	f.ProjectMember(elsewhere, member, models.ProjectRoleAdmin)
	endUser := f.user("enduser", &project.ID)

	// The member signs in to IdentityX, works on another project, has a
	// project of their own; the end user signs in to the project.
	f.login(t, member)
	_, err := f.projects.UpdateProject(testseed.As(member), models.UpdateProjectInput{ProjectID: elsewhere.ID, Name: new("Renamed")})
	must(t, "update elsewhere", err)
	f.project(t, member, nil, "ownthing")
	f.login(t, endUser)
	f.Audit.FailedIf(t.Context(), errs.ErrInvalidCredentials, audit.Event{Action: models.AuditUserLogin, Target: &member.ID})
	// Somebody acts on the member: their own view must not show who.
	_, err = f.projects.UpdateProjectMemberRole(testseed.As(owner), testseed.Caller(testseed.As(owner)), models.UpdateProjectMemberRoleInput{
		ProjectID: project.ID, ActorID: member.ID, Role: models.ProjectRoleAdmin,
	})
	must(t, "change role", err)

	t.Run("project", func(t *testing.T) {
		got, err := f.views.ListProjectAuditLog(testseed.As(owner), project.ID, models.AuditFilter{})
		must(t, "list", err)
		want := []models.AuditAction{models.AuditProjectMemberRoleChanged, models.AuditUserLogin, models.AuditProjectCreated}
		if !slices.Equal(actions(got), want) {
			t.Fatalf("got %v, want %v", actions(got), want)
		}
		// Asking for the member by id finds what they did here: nothing.
		got, err = f.views.ListProjectAuditLog(testseed.As(owner), project.ID, models.AuditFilter{ActorID: &member.ID})
		must(t, "list by actor", err)
		if len(got.Items) != 0 {
			t.Fatalf("a member's activity elsewhere leaked: %v", actions(got))
		}
		login := find(t, mustList(t)(f.views.ListProjectAuditLog(testseed.As(owner), project.ID, models.AuditFilter{})), models.AuditUserLogin)
		if *login.ActorID != endUser.ID || login.OrganizationID == nil || *login.OrganizationID != org.ID {
			t.Fatalf("login = %+v", login)
		}
	})
	t.Run("organization", func(t *testing.T) {
		got := mustList(t)(f.views.ListOrganizationAuditLog(testseed.As(owner), org.ID, models.AuditFilter{}))
		want := []models.AuditAction{
			models.AuditProjectMemberRoleChanged, models.AuditUserLogin, models.AuditProjectCreated, models.AuditOrganizationCreated,
		}
		if !slices.Equal(actions(got), want) {
			t.Fatalf("got %v, want %v", actions(got), want)
		}
	})
	t.Run("user", func(t *testing.T) {
		got := mustList(t)(f.mine(testseed.As(member)))
		want := []models.AuditAction{models.AuditUserLogin, models.AuditProjectCreated, models.AuditProjectUpdated, models.AuditUserLogin}
		if !slices.Equal(actions(got), want) {
			t.Fatalf("got %v, want %v", actions(got), want)
		}
		if got.Items[0].Outcome != models.AuditFailure || got.Items[0].ActorID != nil {
			t.Fatalf("the failed login must show, with nobody behind it: %+v", got.Items[0])
		}
		for _, e := range got.Items {
			if e.ActorID != nil && *e.ActorID != member.ID {
				t.Fatalf("somebody else's entry in the user's view: %+v", e)
			}
		}
		exported, err := f.DB.ExportUserAuditEntries(t.Context(), member.ID)
		must(t, "export", err)
		if len(exported) != len(got.Items) {
			t.Fatalf("export has %d entries, the view %d", len(exported), len(got.Items))
		}
	})
	t.Run("platform", func(t *testing.T) { assertPlatformView(t, f, org.ID, elsewhere.ID, member.ID) })
}

// assertPlatformView checks the default and the drill-downs of the platform
// view over what TestViewsShowOnlyTheirScopeRealDB recorded.
func assertPlatformView(t *testing.T, f *fixture, orgID, projectID, userID uuid.UUID) {
	t.Helper()
	admin := f.user("admin", nil)
	f.PlatformRole(admin, models.PlatformRoleAdmin)
	list := func(in models.ListPlatformAuditLogInput) []models.AuditAction {
		return actions(mustList(t)(f.views.ListPlatformAuditLog(testseed.As(admin), in)))
	}
	if got := list(models.ListPlatformAuditLogInput{}); slices.Contains(got, models.AuditUserLogin) || !slices.Contains(got, models.AuditProjectCreated) {
		t.Fatalf("default must be important only: %v", got)
	}
	if got := list(models.ListPlatformAuditLogInput{IncludeRoutine: new(true)}); !slices.Contains(got, models.AuditUserLogin) {
		t.Fatalf("include_routine: %v", got)
	}
	if got := list(models.ListPlatformAuditLogInput{Action: new(models.AuditUserLogin)}); len(got) != 3 {
		t.Fatalf("filtering by a routine action must find it: %v", got)
	}
	if got := list(models.ListPlatformAuditLogInput{ProjectID: &projectID, IncludeRoutine: new(true)}); len(got) != 2 {
		t.Fatalf("project drill-down: %v", got)
	}
	if got := list(models.ListPlatformAuditLogInput{OrganizationID: &orgID, IncludeRoutine: new(true)}); len(got) != 4 {
		t.Fatalf("organization drill-down: %v", got)
	}
	if got := list(models.ListPlatformAuditLogInput{UserID: &userID, IncludeRoutine: new(true)}); !slices.Contains(got, models.AuditProjectMemberRoleChanged) || len(got) != 5 {
		t.Fatalf("user drill-down must include what was done to them: %v", got)
	}
}

func mustList(t *testing.T) func(*models.AuditEntryList, error) *models.AuditEntryList {
	t.Helper()
	return func(l *models.AuditEntryList, err error) *models.AuditEntryList {
		t.Helper()
		must(t, "list", err)
		return l
	}
}

func TestRetentionRealDB(t *testing.T) {
	f := newFixture(t)
	now := time.Now()
	add := func(important bool, age time.Time) uuid.UUID {
		id := uuid.New()
		must(t, "append", f.Audit.Insert(t.Context(), models.AuditEntry{
			ID: id, OccurredAt: age, Action: models.AuditUserLogin, Important: important,
			Outcome: models.AuditSuccess, ActorKind: models.AuditActorHuman, TargetType: models.AuditTargetUser,
		}))
		return id
	}
	day := 24 * time.Hour
	routine, important := audit.Cutoffs(now)
	keep := []uuid.UUID{add(false, routine.Add(day)), add(true, routine.Add(-day)), add(true, important.Add(day))}
	add(false, routine.Add(-day))
	add(true, important.Add(-day))

	for range 2 { // safe to run again
		must(t, "cleanup", f.work(t, libjobs.New(jobs.CleanupAuditLog, nil)))
	}
	rows, err := f.Pool.Query(t.Context(), `SELECT id FROM audit_log`)
	must(t, "query", err)
	defer rows.Close()
	var left []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		must(t, "scan", rows.Scan(&id))
		left = append(left, id)
	}
	must(t, "rows", rows.Err())
	if len(left) != len(keep) {
		t.Fatalf("%d entries left, want %d", len(left), len(keep))
	}
	for _, id := range keep {
		if !slices.Contains(left, id) {
			t.Errorf("%s was removed too early", id)
		}
	}
}

func TestAppendOnlyAndIdempotentRealDB(t *testing.T) {
	f := newFixture(t)
	entry := models.AuditEntry{
		ID: uuid.NewV7(), OccurredAt: time.Now(), Action: models.AuditUserLogin, Outcome: models.AuditSuccess,
		ActorKind: models.AuditActorHuman, TargetType: models.AuditTargetUser,
	}
	for range 2 {
		must(t, "append", f.work(t, libjobs.New(kitaudit.AppendJob, entry)))
	}
	var n int
	must(t, "count", f.Pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_log`).Scan(&n))
	if n != 1 {
		t.Fatalf("a retried job wrote %d entries", n)
	}
	_, err := f.Pool.Exec(t.Context(), `UPDATE audit_log SET outcome = 'failure'`)
	if err == nil || !strings.Contains(err.Error(), "append-only") {
		t.Fatalf("an entry could be changed: %v", err)
	}
}
