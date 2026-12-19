package authz

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"IdentityX/errs"
	"IdentityX/models"
	"IdentityX/ports"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

// ── Repos ─────────────────────────────────────────────────────────────────

// repos holds the Mockio repos a Service reads. Seed the rows a test needs,
// then call service(): it registers the not-found answers last, because
// Mockio answers with the first stub that matches.
type repos struct {
	projects ports.ProjectRepo
	orgs     ports.OrganizationRepo
	platform ports.PlatformRolesRepo
}

func newRepos(t *testing.T) *repos {
	t.Helper()
	ctrl := mock.NewMockController(t)
	return &repos{
		projects: mock.Mock[ports.ProjectRepo](ctrl),
		orgs:     mock.Mock[ports.OrganizationRepo](ctrl),
		platform: mock.Mock[ports.PlatformRolesRepo](ctrl),
	}
}

func (r *repos) project(p *models.Project) *repos {
	_ = mock.When(r.projects.GetByID(mock.AnyContext(), mock.Equal(p.ID))).ThenReturn(p, nil)
	return r
}

func (r *repos) projectRole(actorID, projectID uuid.UUID, role models.ProjectRole) *repos {
	_ = mock.When(r.projects.GetRole(mock.AnyContext(), mock.Equal(actorID), mock.Equal(projectID))).ThenReturn(role, nil)
	return r
}

func (r *repos) orgRole(actorID, orgID uuid.UUID, role models.OrganizationRole) *repos {
	_ = mock.When(r.orgs.GetRole(mock.AnyContext(), mock.Equal(actorID), mock.Equal(orgID))).ThenReturn(role, nil)
	return r
}

func (r *repos) platformRole(actorID uuid.UUID, role models.PlatformRole) *repos {
	_ = mock.When(r.platform.GetRole(mock.AnyContext(), mock.Equal(actorID))).ThenReturn(role, nil)
	return r
}

func (r *repos) service() *Service {
	_ = mock.When(r.projects.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(nil, database.ErrNotFound)
	_ = mock.When(r.projects.GetRole(mock.AnyContext(), mock.Any[uuid.UUID](), mock.Any[uuid.UUID]())).ThenReturn(models.ProjectRole(""), database.ErrNotFound)
	_ = mock.When(r.orgs.GetRole(mock.AnyContext(), mock.Any[uuid.UUID](), mock.Any[uuid.UUID]())).ThenReturn(models.OrganizationRole(""), database.ErrNotFound)
	_ = mock.When(r.platform.GetRole(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(models.PlatformRole(""), database.ErrNotFound)
	return New(r.orgs, r.projects, r.platform)
}

// ── Helpers ──────────────────────────────────────────────────────────────

var (
	user1 = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	user2 = uuid.MustParse("22222222-2222-2222-2222-222222222222")
	org1  = uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	proj1 = uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
	proj2 = uuid.MustParse("cccccccc-cccc-cccc-cccc-cccccccccccc")
)

// ctxAs seeds the context identity the auth middleware would have written,
// so a check under test resolves the caller the way production does.
func ctxAs(actorID uuid.UUID) context.Context {
	return models.WithIdentity(context.Background(), &models.Identity{
		Sub: models.Subject{ID: actorID},
	})
}

func forbidden(err error) bool {
	return errors.Is(err, libauthz.ErrInsufficientRole)
}

// ── CheckProject: direct project membership ──────────────────────────────

func TestCheckProjectDirectMemberPasses(t *testing.T) {
	s := newRepos(t).project(&models.Project{ID: proj1}).projectRole(user1, proj1, models.ProjectRoleAdmin).service()
	err := s.CheckProject(ctxAs(user1), proj1, models.ProjectRoleAdmin)
	if err != nil {
		t.Fatalf("expected admin to pass, got %v", err)
	}
}

func TestCheckProjectDirectMemberInsufficientRole(t *testing.T) {
	s := newRepos(t).project(&models.Project{ID: proj1}).projectRole(user1, proj1, models.ProjectRoleMember).service()
	err := s.CheckProject(ctxAs(user1), proj1, models.ProjectRoleAdmin)
	if !forbidden(err) {
		t.Fatalf("expected forbidden, got %v", err)
	}
}

// ── CheckProject: org fallback ───────────────────────────────────────────

func TestCheckProjectOrgMemberFallsBack(t *testing.T) {
	// user1 has no project_members row but is an org member — the org role
	// casts onto the project (member → member).
	s := newRepos(t).project(&models.Project{ID: proj1, OrganizationID: &org1}).orgRole(user1, org1, models.OrganizationRoleMember).service()
	err := s.CheckProject(ctxAs(user1), proj1, models.ProjectRoleMember)
	if err != nil {
		t.Fatalf("expected org member to fall back, got %v", err)
	}
}

func TestCheckProjectOrgOwnerFallsBackToOwner(t *testing.T) {
	// the org owner who created the project holds no project_members row —
	// the original lockout bug; the org owner must be project-owner-equivalent.
	s := newRepos(t).project(&models.Project{ID: proj1, OrganizationID: &org1}).orgRole(user1, org1, models.OrganizationRoleOwner).service()
	err := s.CheckProject(ctxAs(user1), proj1, models.ProjectRoleAdmin)
	if err != nil {
		t.Fatalf("expected org owner to pass admin check via fallback, got %v", err)
	}
}

func TestCheckProjectOrgMemberInsufficientCastRole(t *testing.T) {
	// org member cast = project member (rank 0) < admin (rank 1) → forbidden.
	s := newRepos(t).project(&models.Project{ID: proj1, OrganizationID: &org1}).orgRole(user1, org1, models.OrganizationRoleMember).service()
	err := s.CheckProject(ctxAs(user1), proj1, models.ProjectRoleAdmin)
	if !forbidden(err) {
		t.Fatalf("expected forbidden, got %v", err)
	}
}

func TestCheckProjectDirectRoleBeatsOrgRole(t *testing.T) {
	// a project_members row wins over the org fallback — both paths grant
	// member access here, and neither must conflict.
	s := newRepos(t).project(&models.Project{ID: proj1, OrganizationID: &org1}).projectRole(user1, proj1, models.ProjectRoleMember).orgRole(user1, org1, models.OrganizationRoleMember).service()
	err := s.CheckProject(ctxAs(user1), proj1, models.ProjectRoleMember)
	if err != nil {
		t.Fatalf("expected pass, got %v", err)
	}
}

// ── CheckProject: non-members and unknown projects ───────────────────────

func TestCheckProjectNonMemberInOrgProjectForbidden(t *testing.T) {
	s := newRepos(t).project(&models.Project{ID: proj1, OrganizationID: &org1}).service() // user2 has no org role
	err := s.CheckProject(ctxAs(user2), proj1, models.ProjectRoleMember)
	if !forbidden(err) {
		t.Fatalf("expected forbidden, got %v", err)
	}
}

func TestCheckProjectNonMemberOrglessProjectForbidden(t *testing.T) {
	// a platform-created project has no org — no fallback, pure member check.
	s := newRepos(t).project(&models.Project{ID: proj2}).service() // OrganizationID nil
	err := s.CheckProject(ctxAs(user2), proj2, models.ProjectRoleMember)
	if !forbidden(err) {
		t.Fatalf("expected forbidden, got %v", err)
	}
}

func TestCheckProjectUnknownProjectNotFound(t *testing.T) {
	s := newRepos(t).service()
	err := s.CheckProject(ctxAs(user1), proj1, models.ProjectRoleMember)
	if err == nil || !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("expected NotFound, got %v", err)
	}
}

// ── CheckOrg ─────────────────────────────────────────────────────────────

func TestCheckOrgPassesAndRejects(t *testing.T) {
	s := newRepos(t).
		orgRole(user1, org1, models.OrganizationRoleAdmin).
		orgRole(user2, org1, models.OrganizationRoleMember).
		service()
	err := s.CheckOrg(ctxAs(user1), org1, models.OrganizationRoleAdmin)
	if err != nil {
		t.Fatalf("expected admin to pass, got %v", err)
	}
	err = s.CheckOrg(ctxAs(user2), org1, models.OrganizationRoleAdmin)
	if !forbidden(err) {
		t.Fatalf("expected forbidden for insufficient role, got %v", err)
	}
	err = s.CheckOrg(ctxAs(uuid.New()), org1, models.OrganizationRoleMember)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("expected NotFound for non-member, got %v", err)
	}
}

// ── CheckPlatform ────────────────────────────────────────────────────────

func TestCheckPlatformTiers(t *testing.T) {
	s := newRepos(t).platformRole(user1, models.PlatformRoleSuperAdmin).platformRole(user2, models.PlatformRoleSupport).service()
	err := s.CheckPlatform(ctxAs(user1), models.PlatformRoleAdmin)
	if err != nil {
		t.Fatalf("expected super_admin to pass admin check, got %v", err)
	}
	err = s.CheckPlatform(ctxAs(user2), models.PlatformRoleAdmin)
	if !forbidden(err) {
		t.Fatalf("expected support to be forbidden for admin check, got %v", err)
	}
	err = s.CheckPlatform(ctxAs(uuid.New()), models.PlatformRoleSupport)
	if !forbidden(err) {
		t.Fatalf("expected unknown actor to be forbidden, got %v", err)
	}
}

var _ libauthz.Role = models.PlatformRoleAdmin // PlatformRole satisfies the shared Role interface

// ── Scope checkers ───────────────────────────────────────────────────────

// ctxScoped seeds a context identity carrying a project id, the shape a
// project-scoped actor (or a project-scoped service key) would have.
func ctxScoped(actorID, projectID uuid.UUID) context.Context {
	return models.WithIdentity(context.Background(), &models.Identity{
		Sub: models.Subject{ID: actorID, ProjectID: &projectID},
	})
}

// TestScopeCheckersRegistry asserts the registry carries the platform-only
// scope the spec's x-scope annotations name — resolver fail-fast would not
// boot if it did not, but the registry is the extensibility point and the
// test pins its shape.
func TestScopeCheckersRegistry(t *testing.T) {
	s := newRepos(t).service()
	checkers := s.ScopeCheckers()
	if len(checkers) != 1 {
		t.Fatalf("expected exactly the platform-only checker, got %d entries", len(checkers))
	}
	if _, ok := checkers["platform-only"]; !ok {
		t.Fatal("registry must expose the platform-only scope")
	}
}

// TestRequirePlatformClient asserts the platform-only checker's unit
// behavior: it passes a platform-level identity, rejects a project-scoped
// one, and rejects an unauthenticated context.
func TestRequirePlatformClient(t *testing.T) {
	s := newRepos(t).service()
	checker := s.ScopeCheckers()["platform-only"]
	if checker == nil {
		t.Fatal("platform-only checker missing from registry")
	}

	err := checker(models.WithIdentity(context.Background(), &models.Identity{
		Sub: models.Subject{ID: uuid.New(), ProjectID: nil},
	}))
	if err != nil {
		t.Fatalf("platform-level identity must pass the scope, got %v", err)
	}
	err = checker(ctxScoped(uuid.New(), uuid.New()))
	if !errors.Is(err, errs.ErrPlatformOnly) {
		t.Fatalf("project-scoped identity must be rejected with 401, got %v", err)
	}
	err = checker(context.Background())
	if !errors.Is(err, errs.ErrNoIdentity) {
		t.Fatalf("unauthenticated context must be rejected with 401, got %v", err)
	}
}
