package authz

import (
	"context"
	"errors"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpserver"
)

type Service struct {
	db *sqlc.DB
}

func New(db *sqlc.DB) *Service {
	return &Service{db: db}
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
// contexts are rejected.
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
// miss. Adding a scope is one spec line plus one entry here — kit/httpserver
// needs no further wiring.
func (s *Service) ScopeCheckers() map[string]httpserver.ScopeChecker {
	return map[string]httpserver.ScopeChecker{
		"platform-only": s.requirePlatformClient,
	}
}

// ProjectRole is an actor's role in a project: the higher of the one they have
// in it and the one they have in its organization, which counts the same (org
// admin → project admin). It is nil when they have neither.
func (s *Service) ProjectRole(ctx context.Context, actorID uuid.UUID, project *models.Project) (*models.ProjectRole, error) {
	var role *models.ProjectRole
	direct, err := s.db.GetProjectMemberByID(ctx, sqlc.GetProjectMemberByIDParams{ActorID: actorID, ProjectID: project.ID})
	if err != nil {
		return nil, err
	}
	if direct != nil {
		role = &direct.Role
	}
	if project.OrganizationID == nil {
		return role, nil
	}
	inOrg, err := s.db.GetOrganizationMember(ctx, sqlc.GetOrganizationMemberParams{ActorID: actorID, OrganizationID: *project.OrganizationID})
	if errors.Is(err, database.ErrNotFound) {
		return role, nil
	}
	if err != nil {
		return nil, err
	}
	return new(HigherRole(role, inOrg.Role)), nil
}

// HigherRole is the higher of a role in a project, if any, and one in its
// organization.
func HigherRole(direct *models.ProjectRole, inOrg models.OrganizationRole) models.ProjectRole {
	if direct != nil && direct.Rank() >= inOrg.Rank() {
		return *direct
	}
	return models.ProjectRole(inOrg)
}

// CheckManage is who may change somebody's role, or remove them: whoever is
// above them. Owners also manage each other. The main owner is nobody's to
// manage, which the caller checks.
func CheckManage(mine, theirs libauthz.Role) error {
	if theirs.Rank() < mine.Rank() || mine.Rank() == models.ProjectRoleOwner.Rank() {
		return nil
	}
	return libauthz.ErrInsufficientRole
}

// CheckProject gates a project-scoped operation: the caller, resolved from
// the context identity, needs at least minRole on the project (ProjectRole).
//
// A missing project surfaces as NotFound (the resource does not exist); a
// missing role surfaces as Forbidden.
func (s *Service) CheckProject(ctx context.Context, projectID uuid.UUID, minRole models.ProjectRole) error {
	userID, err := callerID(ctx)
	if err != nil {
		return err
	}

	project, err := s.db.GetProjectByID(ctx, projectID)
	if err != nil {
		return err
	}

	return s.CheckProjectOf(ctx, userID, project, minRole)
}

// CheckProjectOf is CheckProject for somebody other than the caller.
func (s *Service) CheckProjectOf(ctx context.Context, actorID uuid.UUID, project *models.Project, minRole models.ProjectRole) error {
	role, err := s.ProjectRole(ctx, actorID, project)
	if err != nil {
		return err
	}
	if role == nil {
		return libauthz.ErrInsufficientRole
	}
	return libauthz.AtLeast(*role, minRole)
}

// ProjectOwner is who owns the project: for an organization's project, the
// organization's owner.
func (s *Service) ProjectOwner(ctx context.Context, project *models.Project) (uuid.UUID, error) {
	if project.OrganizationID == nil {
		return project.OwnerID, nil
	}
	org, err := s.db.GetOrganizationByID(ctx, *project.OrganizationID)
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
	project, err := s.db.GetProjectByID(ctx, projectID)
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

	return s.CheckOrgOf(ctx, userID, orgID, minRole)
}

// CheckOrgOf is CheckOrg for somebody other than the caller.
func (s *Service) CheckOrgOf(ctx context.Context, actorID, orgID uuid.UUID, minRole models.OrganizationRole) error {
	member, err := s.db.GetOrganizationMember(ctx, sqlc.GetOrganizationMemberParams{ActorID: actorID, OrganizationID: orgID})
	if err != nil {
		return err
	}
	return libauthz.AtLeast(member.Role, minRole)
}

// CheckPlatform gates a platform-scoped operation: the caller (resolved
// from the context identity) must hold at least minRole on the platform.
// Actors with no platform role are Forbidden.
func (s *Service) CheckPlatform(ctx context.Context, minRole models.PlatformRole) error {
	userID, err := callerID(ctx)
	if err != nil {
		return err
	}

	role, err := s.db.GetPlatformRoleByActor(ctx, userID)
	if err != nil {
		return err
	}
	if role == nil {
		return libauthz.ErrInsufficientRole
	}
	return libauthz.AtLeast(*role, minRole)
}
