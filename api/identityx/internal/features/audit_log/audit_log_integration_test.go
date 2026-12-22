package audit_log_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/authz"
	"IdentityX/internal/domains"
	"IdentityX/internal/features/api_keys"
	"IdentityX/internal/features/audit_log"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/profiles"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/jobs"
	"IdentityX/internal/keys"
	"IdentityX/internal/problems"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testrepos"
	"IdentityX/models"
	"lib/crypto"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/testdb"
	"github.com/TrieOH/ts/kit/validator"

	"github.com/jackc/pgx/v5/pgxpool"
)

// dns answers every lookup with the same records.
type dns struct{ values []string }

func (d *dns) LookupTXT(context.Context, string) ([]string, error) { return d.values, nil }

var _ domains.Resolver = (*dns)(nil)

type fixture struct {
	pool     *pgxpool.Pool
	tx       database.TxRunner
	r        *testrepos.Repos
	log      *audit.Log
	views    *audit_log.Operations
	orgs     *organizations.Operations
	projects *projects.Operations
	apiKeys  *api_keys.Operations
	dns      *dns
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	validator.SetupValidator()
	database.UseConstraints(problems.Constraints())
	pool := testdb.Postgres(t, "../../../db/migrations")
	f := &fixture{pool: pool, tx: database.NewPGXTxRunner(pool), r: testrepos.New(sqlc.New(pool)), dns: &dns{}}
	f.log = f.r.Audit()
	f.wire(f.log)
	return f
}

// wire builds the operations over log.
func (f *fixture) wire(log *audit.Log) {
	r := f.r
	az := authz.New(r.Organizations, r.Projects, r.PlatformRoles)
	keysMgr := keys.NewManager(r.CryptoKeys, r.Projects, keys.Config{
		KeyLifetime: 168 * time.Hour, RefreshTTL: 7 * time.Hour, RotateInterval: time.Hour,
	}, keys.WithKeyGen(func(models.CryptoKeyType) (*crypto.KeyPair, error) {
		return &crypto.KeyPair{Public: "pub", EncryptedPrivate: "enc", Algorithm: "test"}, nil
	}))
	f.views = audit_log.New(audit_log.Deps{Entries: r.AuditLog, Authz: az})
	f.orgs = organizations.New(organizations.Deps{
		Transfers: r.TransferOps(f.tx, log, r.LegalOps(f.tx, log)),
		Actors:    r.Actors, Orgs: r.Organizations, Profiles: r.Profiles, Schemas: r.ProfileSchemas, Authz: az, Audit: log, Tx: f.tx,
	})
	f.projects = projects.New(projects.Deps{
		Legal: r.LegalOps(f.tx, log), Directory: r.Projects, Transfers: r.TransferOps(f.tx, log, r.LegalOps(f.tx, log)),
		Keys: keysMgr, Projects: r.Projects, Orgs: r.Organizations, Actors: r.Actors, Authz: az, Audit: log, Tx: f.tx,
		Domains: r.Projects, DNS: f.dns,
	})
	f.apiKeys = api_keys.New(api_keys.Deps{
		HmacSecret: []byte("k"), Actors: r.Actors, APIKeys: r.APIKeys, Projects: r.Projects, Authz: az, Audit: log, Tx: f.tx,
	})
}

func must(t *testing.T, label string, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", label, err)
	}
}

func (f *fixture) user(t *testing.T, name string, projectID *uuid.UUID) *models.Actor {
	t.Helper()
	email := name + "@example.com"
	a, err := f.r.Actors.Register(t.Context(), models.Actor{
		ProjectID: projectID, AuthMethod: models.PasswordAuthMethod, Email: &email, Type: models.HumanActorType,
	})
	must(t, "register "+name, err)
	return a
}

func as(t *testing.T, a *models.Actor) context.Context {
	t.Helper()
	return models.WithIdentity(t.Context(), &models.Identity{
		Sub:  models.Subject{ID: a.ID, ProjectID: a.ProjectID, Type: a.Type},
		Cred: models.Credential{Type: models.TokenCredentialType},
	})
}

func (f *fixture) org(t *testing.T, owner *models.Actor, slug string) *models.Organization {
	t.Helper()
	org, err := f.orgs.CreateOrganization(as(t, owner), models.CreateOrganizationInput{Name: "Org " + slug, Slug: slug})
	must(t, "create org", err)
	return org
}

func (f *fixture) project(t *testing.T, owner *models.Actor, orgID *uuid.UUID, slug string) *models.Project {
	t.Helper()
	p, err := f.projects.CreateProject(as(t, owner), models.CreateProjectInput{Name: "App " + slug, BrandSlug: slug, OrganizationID: orgID})
	must(t, "create project", err)
	return p
}

func (f *fixture) orgMember(t *testing.T, org *models.Organization, a *models.Actor, role models.OrganizationRole) {
	t.Helper()
	must(t, "org member", f.r.Organizations.AddMember(t.Context(), models.OrganizationMember{OrganizationID: org.ID, ActorID: a.ID, Role: role}))
}

func (f *fixture) projectMember(t *testing.T, p *models.Project, a *models.Actor, role models.ProjectRole) {
	t.Helper()
	must(t, "project member", f.r.Projects.AddMember(t.Context(), models.ProjectMember{
		ProjectID: p.ID, ActorID: a.ID, Role: role, Metadata: json.RawMessage("{}"),
	}))
}

func (f *fixture) platformRole(t *testing.T, a *models.Actor, role models.PlatformRole) {
	t.Helper()
	_, err := f.r.PlatformRoles.Give(t.Context(), a.ID, role, nil)
	must(t, "platform role", err)
}

// login records a login of a, as authn does.
func (f *fixture) login(t *testing.T, a *models.Actor) {
	t.Helper()
	f.log.Observe(t.Context(), audit.ByUser(models.AuditUserLogin, a))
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

func values(t *testing.T, raw *json.RawMessage) map[string]any {
	t.Helper()
	if raw == nil {
		return nil
	}
	var out map[string]any
	must(t, "decode values", json.Unmarshal(*raw, &out))
	return out
}

func TestViewAccessRealDB(t *testing.T) {
	f := newFixture(t)
	owner := f.user(t, "owner", nil)
	org := f.org(t, owner, "acme")
	project := f.project(t, owner, &org.ID, "acmeapp")
	orgAdmin, orgMember := f.user(t, "orgadmin", nil), f.user(t, "orgmember", nil)
	f.orgMember(t, org, orgAdmin, models.OrganizationRoleAdmin)
	f.orgMember(t, org, orgMember, models.OrganizationRoleMember)
	projAdmin, projMember := f.user(t, "projadmin", nil), f.user(t, "projmember", nil)
	f.projectMember(t, project, projAdmin, models.ProjectRoleAdmin)
	f.projectMember(t, project, projMember, models.ProjectRoleMember)
	outsider, endUser := f.user(t, "outsider", nil), f.user(t, "enduser", &project.ID)
	admin, support := f.user(t, "admin", nil), f.user(t, "support", nil)
	f.platformRole(t, admin, models.PlatformRoleAdmin)
	f.platformRole(t, support, models.PlatformRoleSupport)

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
			ctx := as(t, tc.actor)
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
			_, err = f.views.ListMyAuditLog(ctx, models.AuditFilter{})
			must(t, "own view", err)
		})
	}
	_, err := f.views.ListMyAuditLog(t.Context(), models.AuditFilter{})
	if !errors.Is(err, errs.ErrNoIdentity) {
		t.Errorf("own view with no caller: %v", err)
	}
}

func TestViewsShowOnlyTheirScopeRealDB(t *testing.T) {
	f := newFixture(t)
	owner, other := f.user(t, "owner", nil), f.user(t, "other", nil)
	org := f.org(t, owner, "acme")
	project := f.project(t, owner, &org.ID, "acmeapp")
	elsewhere := f.project(t, other, nil, "elsewhere")
	member := f.user(t, "member", nil)
	f.projectMember(t, project, member, models.ProjectRoleMember)
	f.projectMember(t, elsewhere, member, models.ProjectRoleAdmin)
	endUser := f.user(t, "enduser", &project.ID)

	// The member signs in to IdentityX, works on another project, has a
	// project of their own; the end user signs in to the project.
	f.login(t, member)
	_, err := f.projects.UpdateProject(as(t, member), models.UpdateProjectInput{ProjectID: elsewhere.ID, Name: new("Renamed")})
	must(t, "update elsewhere", err)
	f.project(t, member, nil, "ownthing")
	f.login(t, endUser)
	f.log.Observe(t.Context(), audit.Event{Action: models.AuditUserLogin, Target: &member.ID, Failed: true})
	// Somebody acts on the member: their own view must not show who.
	_, err = f.projects.UpdateProjectMemberRole(as(t, owner), models.UpdateProjectMemberRoleInput{
		ProjectID: project.ID, ActorID: member.ID, Role: models.ProjectRoleAdmin,
	})
	must(t, "change role", err)

	t.Run("project", func(t *testing.T) {
		got, err := f.views.ListProjectAuditLog(as(t, owner), project.ID, models.AuditFilter{})
		must(t, "list", err)
		want := []models.AuditAction{models.AuditProjectMemberRoleChanged, models.AuditUserLogin, models.AuditProjectCreated}
		if !slices.Equal(actions(got), want) {
			t.Fatalf("got %v, want %v", actions(got), want)
		}
		// Asking for the member by id finds what they did here: nothing.
		got, err = f.views.ListProjectAuditLog(as(t, owner), project.ID, models.AuditFilter{ActorID: &member.ID})
		must(t, "list by actor", err)
		if len(got.Items) != 0 {
			t.Fatalf("a member's activity elsewhere leaked: %v", actions(got))
		}
		login := find(t, mustList(t)(f.views.ListProjectAuditLog(as(t, owner), project.ID, models.AuditFilter{})), models.AuditUserLogin)
		if *login.ActorID != endUser.ID || login.OrganizationID == nil || *login.OrganizationID != org.ID {
			t.Fatalf("login = %+v", login)
		}
	})
	t.Run("organization", func(t *testing.T) {
		got := mustList(t)(f.views.ListOrganizationAuditLog(as(t, owner), org.ID, models.AuditFilter{}))
		want := []models.AuditAction{
			models.AuditProjectMemberRoleChanged, models.AuditUserLogin, models.AuditProjectCreated, models.AuditOrganizationCreated,
		}
		if !slices.Equal(actions(got), want) {
			t.Fatalf("got %v, want %v", actions(got), want)
		}
	})
	t.Run("user", func(t *testing.T) {
		got := mustList(t)(f.views.ListMyAuditLog(as(t, member), models.AuditFilter{}))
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
		exported, err := f.r.AuditLog.ExportUser(t.Context(), member.ID)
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
	admin := f.user(t, "admin", nil)
	f.platformRole(t, admin, models.PlatformRoleAdmin)
	list := func(in models.ListPlatformAuditLogInput) []models.AuditAction {
		return actions(mustList(t)(f.views.ListPlatformAuditLog(as(t, admin), in)))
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

func TestPagingAndFiltersRealDB(t *testing.T) {
	f := newFixture(t)
	owner := f.user(t, "owner", nil)
	project := f.project(t, owner, nil, "acmeapp")
	a, b := f.user(t, "a", &project.ID), f.user(t, "b", &project.ID)
	for range 5 {
		f.login(t, a)
		f.login(t, b)
	}
	ctx := as(t, owner)

	var seen []uuid.UUID
	filter := models.AuditFilter{Limit: new(4)}
	for pages := 0; ; pages++ {
		page := mustList(t)(f.views.ListProjectAuditLog(ctx, project.ID, filter))
		for _, e := range page.Items {
			seen = append(seen, e.ID)
		}
		if page.NextCursor == nil {
			if pages != 2 {
				t.Fatalf("11 entries by 4 took %d pages", pages+1)
			}
			break
		}
		filter.Cursor = page.NextCursor
		f.login(t, a) // new entries never shift the pages behind the cursor
	}
	if len(seen) != 11 {
		t.Fatalf("saw %d entries, want 11", len(seen))
	}
	slices.SortFunc(seen, func(x, y uuid.UUID) int { return strings.Compare(x.String(), y.String()) })
	if len(slices.Compact(seen)) != 11 {
		t.Fatal("an entry came twice")
	}

	count := func(fl models.AuditFilter) int {
		return len(mustList(t)(f.views.ListProjectAuditLog(ctx, project.ID, fl)).Items)
	}
	if n := count(models.AuditFilter{ActorID: &b.ID}); n != 5 {
		t.Errorf("actor filter: %d", n)
	}
	if n := count(models.AuditFilter{TargetID: &project.ID}); n != 1 {
		t.Errorf("target filter: %d", n)
	}
	if n := count(models.AuditFilter{Action: new(models.AuditProjectCreated)}); n != 1 {
		t.Errorf("action filter: %d", n)
	}
	now := time.Now()
	if since, until := count(models.AuditFilter{Since: &now}), count(models.AuditFilter{Until: &now}); since != 0 || until == 0 {
		t.Errorf("time filters: since %d, until %d", since, until)
	}
	_, err := f.views.ListProjectAuditLog(ctx, project.ID, models.AuditFilter{Action: new(models.AuditAction("nope"))})
	if !errors.Is(err, errs.ErrInvalidAuditAction) {
		t.Errorf("unknown action: %v", err)
	}
}

// failing is a log whose writes never land.
type failing struct{}

var errDown = errors.New("audit store down")

func (failing) Append(context.Context, models.AuditEntry) error { return errDown }

func TestImportantEntriesCommitWithTheirChangeRealDB(t *testing.T) {
	f := newFixture(t)
	owner := f.user(t, "owner", nil)
	project := f.project(t, owner, nil, "acmeapp")
	count := func() (n int) {
		must(t, "count", f.pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_log`).Scan(&n))
		return n
	}
	before := count()

	// The change fails after its entry was written: neither stays.
	errLate := errors.New("late failure")
	err := f.tx.WithinTx(t.Context(), func(ctx context.Context) error {
		must(t, "record", f.log.Record(ctx, audit.Event{Action: models.AuditProjectDeleted, Target: &project.ID}))
		return errLate
	})
	if !errors.Is(err, errLate) || count() != before {
		t.Fatalf("err = %v, entries %d -> %d", err, before, count())
	}

	// The entry can't be written: the change doesn't happen.
	f.wire(audit.New(failing{}, nil))
	ctx := as(t, owner)
	_, err = f.projects.CreateProject(ctx, models.CreateProjectInput{Name: "Never", BrandSlug: "never"})
	if !errors.Is(err, errDown) {
		t.Fatalf("create: %v", err)
	}
	_, _, err = f.apiKeys.Create(ctx, models.CreateAPIKeyInput{Name: "never", ProjectID: &project.ID})
	if !errors.Is(err, errDown) {
		t.Fatalf("create key: %v", err)
	}
	err = f.projects.DeleteProject(ctx, project.ID)
	if !errors.Is(err, errDown) {
		t.Fatalf("delete: %v", err)
	}
	owned, err := f.r.Projects.ListOwned(t.Context(), owner.ID)
	must(t, "list owned", err)
	apiKeys, err := f.r.APIKeys.ListByProject(t.Context(), project.ID)
	must(t, "list keys", err)
	if len(owned) != 1 || owned[0].ID != project.ID || len(apiKeys) != 0 {
		t.Fatalf("a change went through without its entry: %d projects, %d keys", len(owned), len(apiKeys))
	}
}

func TestProjectLifecycleEntriesRealDB(t *testing.T) {
	f := newFixture(t)
	owner, heir := f.user(t, "owner", nil), f.user(t, "heir", nil)
	from, to := f.org(t, owner, "from-org"), f.org(t, owner, "to-org")
	project := f.project(t, owner, &from.ID, "acmeapp")
	rival := f.project(t, heir, nil, "rivalapp")
	ctx := as(t, owner)

	key, _, err := f.apiKeys.Create(ctx, models.CreateAPIKeyInput{Name: "ci", ProjectID: &project.ID})
	must(t, "create key", err)
	must(t, "revoke key", f.apiKeys.RevokeAPIKey(ctx, project.ID, key.ID))

	// Both projects claim a domain; the rival has it verified and loses it.
	for _, p := range []struct {
		ctx context.Context
		id  uuid.UUID
	}{{as(t, heir), rival.ID}, {ctx, project.ID}} {
		set, err := f.projects.SetProjectDomain(p.ctx, p.id, "acme.example.com")
		must(t, "set domain", err)
		_, err = f.projects.VerifyProjectDomain(p.ctx, p.id)
		if !errors.Is(err, errs.ErrDomainNotVerified) {
			t.Fatalf("verify without a record: %v", err)
		}
		f.dns.values = []string{"idx-verify=" + *set.DomainToken}
		_, err = f.projects.VerifyProjectDomain(p.ctx, p.id)
		must(t, "verify domain", err)
		f.dns.values = nil
	}
	_, err = f.projects.TransferProject(ctx, models.TransferProjectInput{ProjectID: project.ID, TargetOrganizationID: &to.ID})
	must(t, "transfer", err)

	lost := find(t, mustList(t)(f.views.ListProjectAuditLog(as(t, heir), rival.ID, models.AuditFilter{})), models.AuditProjectDomainUnverified)
	if lost.ActorKind != models.AuditActorSystem || lost.ActorID != nil || lost.IP != nil {
		t.Fatalf("the project that lost its domain learns who took it: %+v", lost)
	}

	moved := func(org uuid.UUID) models.AuditEntry {
		return find(t, mustList(t)(f.views.ListOrganizationAuditLog(ctx, org, models.AuditFilter{})), models.AuditProjectTransferred)
	}
	entry := moved(from.ID)
	if entry.ID != moved(to.ID).ID {
		t.Fatal("both organizations must see the transfer")
	}
	if b, a := values(t, entry.Before), values(t, entry.After); b["organization_id"] != from.ID.String() || a["organization_id"] != to.ID.String() {
		t.Fatalf("transfer: %v -> %v", b, a)
	}

	log := mustList(t)(f.views.ListProjectAuditLog(ctx, project.ID, models.AuditFilter{}))
	want := []models.AuditAction{
		models.AuditProjectTransferred, models.AuditProjectDomainVerified, models.AuditProjectDomainVerified,
		models.AuditProjectDomainSet, models.AuditAPIKeyRevoked, models.AuditAPIKeyCreated, models.AuditProjectCreated,
	}
	if !slices.Equal(actions(log), want) {
		t.Fatalf("got %v, want %v", actions(log), want)
	}
	if log.Items[1].Outcome != models.AuditSuccess || log.Items[2].Outcome != models.AuditFailure {
		t.Fatal("a refused verification must read as a failure")
	}
}

// TestPlatformKeyEntriesRealDB — a platform key belongs to no project, so
// only the platform's view shows it.
func TestPlatformKeyEntriesRealDB(t *testing.T) {
	f := newFixture(t)
	admin := f.user(t, "admin", nil)
	_, err := f.r.PlatformRoles.Give(t.Context(), admin.ID, models.PlatformRoleSuperAdmin, nil)
	must(t, "make admin", err)
	created, err := f.apiKeys.CreatePlatformAPIKey(as(t, admin), "website", nil)
	must(t, "create key", err)
	must(t, "revoke key", f.apiKeys.RevokePlatformAPIKey(as(t, admin), created.Key.ID))

	got := mustList(t)(f.views.ListPlatformAuditLog(as(t, admin), models.ListPlatformAuditLogInput{}))
	if want := []models.AuditAction{models.AuditAPIKeyRevoked, models.AuditAPIKeyCreated}; !slices.Equal(actions(got), want) {
		t.Fatalf("got %v, want %v", actions(got), want)
	}
	for _, e := range got.Items {
		if !e.Important || e.ProjectID != nil || e.ActorID == nil || *e.ActorID != admin.ID || e.TargetID == nil || *e.TargetID != created.Key.ID {
			t.Errorf("entry = %+v", e)
		}
	}
	var raw string
	must(t, "dump", f.pool.QueryRow(t.Context(), `SELECT string_agg(a::text, ' ') FROM audit_log a`).Scan(&raw))
	if !strings.Contains(raw, "website") || strings.Contains(raw, created.RawKey) {
		t.Fatalf("the entries must name the key and never hold it: %s", raw)
	}

	// Without its entry, neither change happens.
	kept, err := f.apiKeys.CreatePlatformAPIKey(as(t, admin), "kept", nil)
	must(t, "create key", err)
	_, err = f.pool.Exec(t.Context(), `ALTER TABLE audit_log RENAME TO audit_log_gone`)
	must(t, "break the log", err)
	t.Cleanup(func() {
		_, err := f.pool.Exec(context.WithoutCancel(t.Context()), `ALTER TABLE audit_log_gone RENAME TO audit_log`)
		must(t, "mend the log", err)
	})
	_, err = f.apiKeys.CreatePlatformAPIKey(as(t, admin), "never", nil)
	if err == nil {
		t.Error("a key was created without its entry")
	}
	err = f.apiKeys.RevokePlatformAPIKey(as(t, admin), kept.Key.ID)
	if err == nil {
		t.Error("a key was revoked without its entry")
	}
	if _, ok := f.apiKeys.KeyProject(t.Context(), kept.RawKey); !ok {
		t.Error("the refused revocation stopped the key")
	}
}

func TestEntriesSurviveDeletionRealDB(t *testing.T) {
	f := newFixture(t)
	admin := f.user(t, "admin", nil)
	f.platformRole(t, admin, models.PlatformRoleAdmin)
	gone := f.user(t, "gone", nil)
	project := f.project(t, gone, nil, "goneapp")
	f.login(t, gone)
	org := f.org(t, admin, "gone-org")
	must(t, "delete org", f.orgs.DeleteOrganization(as(t, admin), org.ID))
	_, err := f.pool.Exec(t.Context(), `DELETE FROM organizations WHERE id = $1`, org.ID)
	must(t, "purge org", err)

	// The account and its paused project, past the grace window.
	must(t, "deactivate", f.r.Actors.Deactivate(t.Context(), gone.ID))
	must(t, "pause projects", f.r.Projects.DeactivatePersonalByOwner(t.Context(), gone.ID))
	_, err = f.pool.Exec(t.Context(), `UPDATE actors SET deactivated_at = NOW() - INTERVAL '31 days' WHERE id = $1`, gone.ID)
	must(t, "backdate", err)
	must(t, "purge", jobs.NewEraser(sqlc.New(f.pool), f.tx, f.log, testrepos.Hasher(), testrepos.NoQueue{}).PurgeAccounts(t.Context(), jobs.PurgeDeactivatedActorsArgs{}))
	var left int
	must(t, "count", f.pool.QueryRow(t.Context(), `SELECT count(*) FROM actors WHERE id = $1`, gone.ID).Scan(&left))
	if left != 0 {
		t.Fatal("the account wasn't purged")
	}

	list := func(in models.ListPlatformAuditLogInput) *models.AuditEntryList {
		in.IncludeRoutine = new(true)
		return mustList(t)(f.views.ListPlatformAuditLog(as(t, admin), in))
	}
	if got := actions(list(models.ListPlatformAuditLogInput{UserID: &gone.ID})); !slices.Equal(got, []models.AuditAction{models.AuditUserDeleted, models.AuditUserLogin, models.AuditProjectCreated}) {
		t.Errorf("the deleted user's entries: %v", got)
	}
	byProject := list(models.ListPlatformAuditLogInput{ProjectID: &project.ID})
	if got := actions(byProject); !slices.Equal(got, []models.AuditAction{models.AuditProjectErased, models.AuditProjectDeleted, models.AuditProjectCreated}) {
		t.Errorf("the deleted project's entries: %v", got)
	} else if byProject.Items[0].ActorKind != models.AuditActorSystem {
		t.Errorf("the purge is the system's: %+v", byProject.Items[0])
	}
	if got := actions(list(models.ListPlatformAuditLogInput{OrganizationID: &org.ID})); !slices.Equal(got, []models.AuditAction{models.AuditOrganizationDeleted, models.AuditOrganizationCreated}) {
		t.Errorf("the deleted organization's entries: %v", got)
	}
}

func TestRetentionRealDB(t *testing.T) {
	f := newFixture(t)
	now := time.Now()
	add := func(important bool, age time.Time) uuid.UUID {
		id := uuid.New()
		must(t, "append", f.r.AuditLog.Append(t.Context(), models.AuditEntry{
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

	worker := jobs.NewCleanupAuditLogWorker(f.r.AuditLog)
	for range 2 { // safe to run again
		must(t, "cleanup", worker.Work(t.Context(), jobs.CleanupAuditLogArgs{}))
	}
	rows, err := f.pool.Query(t.Context(), `SELECT id FROM audit_log`)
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
	worker := jobs.NewAppendAuditEntryWorker(f.r.AuditLog)
	for range 2 {
		must(t, "append", worker.Work(t.Context(), audit.AppendArgs{Entry: entry}))
	}
	var n int
	must(t, "count", f.pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_log`).Scan(&n))
	if n != 1 {
		t.Fatalf("a retried job wrote %d entries", n)
	}
	_, err := f.pool.Exec(t.Context(), `UPDATE audit_log SET outcome = 'failure'`)
	if err == nil || !strings.Contains(err.Error(), "append-only") {
		t.Fatalf("an entry could be changed: %v", err)
	}
}

func TestSchemaSyncRecordsOnlyChangesRealDB(t *testing.T) {
	f := newFixture(t)
	ops := func() *profiles.Operations {
		// A fresh schema repo each time, as after a restart: its cache is
		// empty.
		r := testrepos.New(sqlc.New(f.pool))
		return profiles.New(profiles.Deps{Profiles: r.Profiles, Schemas: r.ProfileSchemas, Actors: r.Actors, Audit: f.log})
	}
	boot := audit.AsSystem(t.Context())
	entries := func() []models.AuditEntry {
		out, err := f.r.AuditLog.ListPlatform(t.Context(), models.ListPlatformAuditLogInput{IncludeRoutine: new(true)}, 10)
		must(t, "list", err)
		return out
	}
	for range 3 {
		must(t, "sync", ops().SyncOrganizationSchema(boot))
		must(t, "sync", ops().SyncPlatformProfileSchema(boot))
	}
	got := entries()
	if len(got) != 2 {
		t.Fatalf("three boots with the same schemas left %d entries, want 2", len(got))
	}
	if got[0].ActorKind != models.AuditActorSystem || got[0].ProjectID != nil || values(t, got[0].After)["scope"] != "actor" {
		t.Fatalf("entry = %+v, after = %v", got[0], values(t, got[0].After))
	}
	must(t, "sync a new version", ops().SyncOrganizationSchemaWith(boot, json.RawMessage(`{"type":"object"}`)))
	if got = entries(); len(got) != 3 || values(t, got[0].Before)["version"] != 1.0 || values(t, got[0].After)["version"] != 2.0 {
		t.Fatalf("a new version must leave one entry: %+v", got[0])
	}
}
