package authz

import (
	"context"
	"errors"
	"uuid"

	"IdentityX/errs"
	"IdentityX/models"
	"IdentityX/ports"

	"github.com/TrieOH/ts/kit/database"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/httpserver"
)

type Service struct {
	orgs          ports.OrganizationRepo
	projects      ports.ProjectRepo
	platformRoles ports.PlatformRolesRepo
}

func New(orgs ports.OrganizationRepo, projects ports.ProjectRepo, platformRoles ports.PlatformRolesRepo) *Service {
	return &Service{orgs: orgs, projects: projects, platformRoles: platformRoles}
}

// callerID resolves the authenticated actor from the context identity the
// auth middleware wrote. Every check resolves the caller itself, so the
// interface carries no caller parameter — there is nothing to pass wrong,
// and a caller cannot be checked against a subject other than itself.
func callerID(ctx context.Context) (uuid.UUID, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return uuid.Nil(), err
	}
	return ident.Sub.ID, nil
}

// ── Scope checkers ───────────────────────────────────────────────────────

// requirePlatformClient is the "platform-only" scope checker: the caller
// must be an authenticated platform-level client — human, service, or
// machine with no project scoping. Project-scoped actors and unauthenticated
// contexts are rejected. It is the scope half of the Access-check module,
// enforced by the spec-derived chain, and directly testable as a predicate.
func (s *Service) requirePlatformClient(ctx context.Context) error {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return err
	}
	if ident.Sub.ProjectID != nil {
		return errs.ErrPlatformOnly
	}
	return nil
}

// ScopeCheckers returns the registered scope checkers, keyed by the x-scope
// value the spec declares per operation. The resolver validates every
// x-scope an operation declares against this registry and fails boot on a
// miss. Adding a scope is one spec line plus one entry here — the generic
// mechanism in lib/httpserver needs no further wiring.
func (s *Service) ScopeCheckers() map[string]httpserver.ScopeChecker {
	return map[string]httpserver.ScopeChecker{
		"platform-only": s.requirePlatformClient,
	}
}

// CheckProject gates a project-scoped operation. The caller is resolved
// from the context identity; they pass when they hold at least minRole on
// the project, either directly through a project_members row or by org
// membership: a project's organization is its enclosing scope, so an org
// role casts onto the project (org member → project member, org admin →
// project admin, org owner → project owner). The fallback is what makes
// org management work — the org owner who created a project holds no
// project_members row, only the org role.
//
// A missing project surfaces as NotFound (the resource does not exist); a
// missing role surfaces as Forbidden.
func (s *Service) CheckProject(ctx context.Context, projectID uuid.UUID, minRole models.ProjectRole) error {
	userID, err := callerID(ctx)
	if err != nil {
		return err
	}

	project, err := s.projects.GetByID(ctx, projectID)
	if err != nil {
		return err
	}

	role, err := s.projects.GetRole(ctx, userID, projectID)
	if err == nil {
		return libauthz.AtLeast(role, minRole)
	}
	if !errors.Is(err, database.ErrNotFound) {
		return err
	}

	if project.OrganizationID != nil {
		orgRole, oerr := s.orgs.GetRole(ctx, userID, *project.OrganizationID)
		if oerr != nil {
			return libauthz.DenyIfNotFound(oerr)
		}
		return libauthz.AtLeast(models.ProjectRole(orgRole), minRole)
	}

	return libauthz.DenyIfNotFound(err)
}

// ProjectOwner is who owns the project: for an organization's project, the
// organization's owner.
func (s *Service) ProjectOwner(ctx context.Context, project *models.Project) (uuid.UUID, error) {
	if project.OrganizationID == nil {
		return project.OwnerID, nil
	}
	org, err := s.orgs.GetByID(ctx, *project.OrganizationID)
	if err != nil {
		return uuid.Nil(), err
	}
	return org.OwnerID, nil
}

// CheckProjectOwner gates what only the project's owner decides, in person:
// an API key is refused, the owner's own included.
func (s *Service) CheckProjectOwner(ctx context.Context, projectID uuid.UUID) error {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return err
	}
	if ident.Sub.Type != models.HumanActorType || ident.Cred.Type != models.TokenCredentialType {
		return errs.ErrHumanOnly
	}
	project, err := s.projects.GetByID(ctx, projectID)
	if err != nil {
		return err
	}
	owner, err := s.ProjectOwner(ctx, project)
	if err != nil {
		return err
	}
	if owner != ident.Sub.ID {
		return libauthz.ErrInsufficientRole
	}
	return nil
}

// CheckOrg gates an organization-scoped operation; the caller is resolved
// from the context identity. A missing membership row returns NotFound (404)
// rather than Forbidden (403), taking the exact same single-query path as a
// non-existent organization so callers cannot probe private org existence.
func (s *Service) CheckOrg(ctx context.Context, orgID uuid.UUID, minRole models.OrganizationRole) error {
	userID, err := callerID(ctx)
	if err != nil {
		return err
	}

	role, err := s.orgs.GetRole(ctx, userID, orgID)
	if err != nil {
		return err
	}
	return libauthz.AtLeast(role, minRole)
}

// CheckPlatform gates a platform-scoped operation: the caller (resolved
// from the context identity) must hold at least minRole on the platform.
// Actors with no platform role are Forbidden.
func (s *Service) CheckPlatform(ctx context.Context, minRole models.PlatformRole) error {
	userID, err := callerID(ctx)
	if err != nil {
		return err
	}

	role, err := s.platformRoles.GetRole(ctx, userID)
	if err != nil {
		return libauthz.DenyIfNotFound(err)
	}
	return libauthz.AtLeast(role, minRole)
}
