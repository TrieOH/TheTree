package authz_test

import (
	"testing"

	"IdentityX/internal/testsetup"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
)

// ── Helpers ──────────────────────────────────────────────────────────────

// world is two people, a project of its own, and an organization with one.
type world struct {
	*testsetup.World

	user1, user2 *models.Actor
	org          *models.Organization
	proj         *models.Project // no organization
	orgProj      *models.Project
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := testsetup.New(t)
	owner := w.Actor("owner@trieoh.com")
	org := w.Org(owner, "acme")
	return &world{
		World: w, user1: w.Actor("one@trieoh.com"), user2: w.Actor("two@trieoh.com"),
		org: org, proj: w.Project(owner, nil, "alone"), orgProj: w.Project(owner, org, "inorg"),
	}
}

// ── CheckProject: direct project membership ──────────────────────────────

// ── CheckProject: org fallback ───────────────────────────────────────────

func TestCheckProjectOrgOwnerFallsBackToOwner(t *testing.T) {
	// the org owner who created the project holds no project_members row —
	// the original lockout bug; the org owner must be project-owner-equivalent.
	w := newWorld(t)
	w.OrgMember(w.org, w.user1, models.OrganizationRoleOwner)
	err := w.Authz.CheckProject(testsetup.As(w.user1), w.orgProj.ID, models.ProjectRoleAdmin)
	if err != nil {
		t.Fatalf("expected org owner to pass admin check via fallback, got %v", err)
	}
}

// ── CheckProject: non-members and unknown projects ───────────────────────

// ── CheckOrg ─────────────────────────────────────────────────────────────

// ── CheckPlatform ────────────────────────────────────────────────────────

var _ libauthz.Role = models.PlatformRoleAdmin // PlatformRole satisfies the shared Role interface

// ── Scope checkers ───────────────────────────────────────────────────────
