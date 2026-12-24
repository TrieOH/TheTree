package authz_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/testseed"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
)

// ── Helpers ──────────────────────────────────────────────────────────────

// world is two people, a project of its own, and an organization with one.
type world struct {
	*testseed.World

	user1, user2 *models.Actor
	org          *models.Organization
	proj         *models.Project // no organization
	orgProj      *models.Project
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := testseed.New(t)
	owner := w.Actor("owner@trieoh.com")
	org := w.Org(owner, "acme")
	return &world{
		World: w, user1: w.Actor("one@trieoh.com"), user2: w.Actor("two@trieoh.com"),
		org: org, proj: w.Project(owner, nil, "alone"), orgProj: w.Project(owner, org, "inorg"),
	}
}

func forbidden(err error) bool {
	return errors.Is(err, libauthz.ErrInsufficientRole)
}

// ── CheckProject: direct project membership ──────────────────────────────

func TestCheckProjectDirectMemberPasses(t *testing.T) {
	w := newWorld(t)
	w.ProjectMember(w.proj, w.user1, models.ProjectRoleAdmin)
	err := w.Authz.CheckProject(testseed.As(w.user1), w.proj.ID, models.ProjectRoleAdmin)
	if err != nil {
		t.Fatalf("expected admin to pass, got %v", err)
	}
}

func TestCheckProjectDirectMemberInsufficientRole(t *testing.T) {
	w := newWorld(t)
	w.ProjectMember(w.proj, w.user1, models.ProjectRoleMember)
	err := w.Authz.CheckProject(testseed.As(w.user1), w.proj.ID, models.ProjectRoleAdmin)
	if !forbidden(err) {
		t.Fatalf("expected forbidden, got %v", err)
	}
}

// ── CheckProject: org fallback ───────────────────────────────────────────

func TestCheckProjectOrgMemberFallsBack(t *testing.T) {
	// user1 has no project_members row but is an org member — the org role
	// casts onto the project (member → member).
	w := newWorld(t)
	w.OrgMember(w.org, w.user1, models.OrganizationRoleMember)
	err := w.Authz.CheckProject(testseed.As(w.user1), w.orgProj.ID, models.ProjectRoleMember)
	if err != nil {
		t.Fatalf("expected org member to fall back, got %v", err)
	}
}

func TestCheckProjectOrgOwnerFallsBackToOwner(t *testing.T) {
	// the org owner who created the project holds no project_members row —
	// the original lockout bug; the org owner must be project-owner-equivalent.
	w := newWorld(t)
	w.OrgMember(w.org, w.user1, models.OrganizationRoleOwner)
	err := w.Authz.CheckProject(testseed.As(w.user1), w.orgProj.ID, models.ProjectRoleAdmin)
	if err != nil {
		t.Fatalf("expected org owner to pass admin check via fallback, got %v", err)
	}
}

func TestCheckProjectOrgMemberInsufficientCastRole(t *testing.T) {
	// org member cast = project member (rank 0) < admin (rank 1) → forbidden.
	w := newWorld(t)
	w.OrgMember(w.org, w.user1, models.OrganizationRoleMember)
	err := w.Authz.CheckProject(testseed.As(w.user1), w.orgProj.ID, models.ProjectRoleAdmin)
	if !forbidden(err) {
		t.Fatalf("expected forbidden, got %v", err)
	}
}

func TestCheckProjectDirectRoleBeatsOrgRole(t *testing.T) {
	// a project_members row wins over the org fallback — both paths grant
	// member access here, and neither must conflict.
	w := newWorld(t)
	w.ProjectMember(w.orgProj, w.user1, models.ProjectRoleMember)
	w.OrgMember(w.org, w.user1, models.OrganizationRoleMember)
	err := w.Authz.CheckProject(testseed.As(w.user1), w.orgProj.ID, models.ProjectRoleMember)
	if err != nil {
		t.Fatalf("expected pass, got %v", err)
	}
}

// ── CheckProject: non-members and unknown projects ───────────────────────

func TestCheckProjectNonMemberInOrgProjectForbidden(t *testing.T) {
	w := newWorld(t)
	err := w.Authz.CheckProject(testseed.As(w.user2), w.orgProj.ID, models.ProjectRoleMember)
	if !forbidden(err) {
		t.Fatalf("expected forbidden, got %v", err)
	}
}

func TestCheckProjectNonMemberOrglessProjectForbidden(t *testing.T) {
	// a platform-created project has no org — no fallback, pure member check.
	w := newWorld(t)
	err := w.Authz.CheckProject(testseed.As(w.user2), w.proj.ID, models.ProjectRoleMember)
	if !forbidden(err) {
		t.Fatalf("expected forbidden, got %v", err)
	}
}

func TestCheckProjectUnknownProjectNotFound(t *testing.T) {
	w := newWorld(t)
	err := w.Authz.CheckProject(testseed.As(w.user1), uuid.New(), models.ProjectRoleMember)
	if err == nil || !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("expected NotFound, got %v", err)
	}
}

// ── CheckOrg ─────────────────────────────────────────────────────────────

func TestCheckOrgPassesAndRejects(t *testing.T) {
	w := newWorld(t)
	w.OrgMember(w.org, w.user1, models.OrganizationRoleAdmin)
	w.OrgMember(w.org, w.user2, models.OrganizationRoleMember)
	err := w.Authz.CheckOrg(testseed.As(w.user1), w.org.ID, models.OrganizationRoleAdmin)
	if err != nil {
		t.Fatalf("expected admin to pass, got %v", err)
	}
	err = w.Authz.CheckOrg(testseed.As(w.user2), w.org.ID, models.OrganizationRoleAdmin)
	if !forbidden(err) {
		t.Fatalf("expected forbidden for insufficient role, got %v", err)
	}
	err = w.Authz.CheckOrg(testseed.As(&models.Actor{ID: uuid.New()}), w.org.ID, models.OrganizationRoleMember)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("expected NotFound for non-member, got %v", err)
	}
}

// ── CheckPlatform ────────────────────────────────────────────────────────

func TestCheckPlatformTiers(t *testing.T) {
	w := newWorld(t)
	w.PlatformRole(w.user1, models.PlatformRoleSuperAdmin)
	w.PlatformRole(w.user2, models.PlatformRoleSupport)
	err := w.Authz.CheckPlatform(testseed.As(w.user1), models.PlatformRoleAdmin)
	if err != nil {
		t.Fatalf("expected super_admin to pass admin check, got %v", err)
	}
	err = w.Authz.CheckPlatform(testseed.As(w.user2), models.PlatformRoleAdmin)
	if !forbidden(err) {
		t.Fatalf("expected support to be forbidden for admin check, got %v", err)
	}
	err = w.Authz.CheckPlatform(testseed.As(&models.Actor{ID: uuid.New()}), models.PlatformRoleSupport)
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
	w := newWorld(t)
	checkers := w.Authz.ScopeCheckers()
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
	w := newWorld(t)
	checker := w.Authz.ScopeCheckers()["platform-only"]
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
