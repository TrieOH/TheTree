package members

import (
	"context"
	"encoding/json"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
)

// Project is a project. Its organization's members are its members too, but
// their membership is the organization's: only a direct one is managed here.
type Project struct {
	s   *Service
	row *models.Project
}

func (s *Service) Project(project *models.Project) Project { return Project{s, project} }

func (p Project) check(ctx context.Context, actorID uuid.UUID, atLeast role) error {
	return p.s.authz.CheckProjectOf(ctx, actorID, p.row, atLeast)
}

func (p Project) role(ctx context.Context, actorID uuid.UUID) (*role, error) {
	return p.s.authz.ProjectRole(ctx, actorID, p.row)
}

func (p Project) direct(ctx context.Context, actorID uuid.UUID) (*role, error) {
	member, err := p.s.db.GetProjectMemberByID(ctx, sqlc.GetProjectMemberByIDParams{ActorID: actorID, ProjectID: p.row.ID})
	if err != nil || member == nil {
		return nil, err
	}
	return &member.Role, nil
}

//nolint:unparam // an organization has to read its own
func (p Project) mainOwner(context.Context) (uuid.UUID, error) { return p.row.OwnerID, nil }

func (p Project) drop(ctx context.Context, actorID uuid.UUID) error {
	return p.s.db.RemoveProjectMember(ctx, sqlc.RemoveProjectMemberParams{ActorID: actorID, ProjectID: p.row.ID})
}

//nolint:unparam // an organization says the other one
func (p Project) where() (project, org *uuid.UUID) { return &p.row.ID, nil }

func (p Project) setRole(ctx context.Context, actorID uuid.UUID, to role) (*models.ProjectMember, error) {
	return p.s.db.UpdateProjectMemberRole(ctx, sqlc.UpdateProjectMemberRoleParams{Role: to, ProjectID: p.row.ID, ActorID: actorID})
}

func (p Project) event(what change, actorID uuid.UUID) audit.Event {
	action := map[change]models.AuditAction{
		removed: models.AuditProjectMemberRemoved, left: models.AuditProjectMemberLeft, roleChanged: models.AuditProjectMemberRoleChanged,
	}[what]
	return audit.Event{Action: action, Target: &actorID, ProjectID: &p.row.ID}
}

// notMember says when the one to remove is there through the organization.
func (p Project) notMember(ctx context.Context, actorID uuid.UUID) error {
	has, err := p.role(ctx, actorID)
	if err != nil {
		return err
	}
	if has != nil {
		return errs.ErrRemoveOrgMemberFromProject
	}
	return errs.ErrNotProjectMember
}

func (p Project) noMemberToChange() error { return errs.ErrNotProjectMember }
func (p Project) cantRemoveSelf() error   { return errs.ErrRemoveSelfFromProject }
func (p Project) cantRemoveOwner() error  { return errs.ErrRemoveProjectOwner }
func (p Project) cantDemoteOwner() error  { return errs.ErrCannotDemoteProjectOwner }
func (p Project) ownerCantLeave() error   { return errs.ErrOwnerCannotLeaveProject }
func (p Project) cantLeave() error        { return errs.ErrNotDirectProjectMember }

// CheckOutside refuses somebody who is a member already, by themselves or
// through the project's organization.
func (p Project) CheckOutside(ctx context.Context, actorID uuid.UUID) error {
	direct, err := p.direct(ctx, actorID)
	if err != nil {
		return err
	}
	if direct != nil {
		return errs.ErrAlreadyProjectMember
	}
	has, err := p.role(ctx, actorID)
	if err == nil && has != nil {
		err = errs.ErrOrgMemberAlreadyInProject
	}
	return err
}

// Add makes somebody a member, in the caller's transaction.
func (p Project) Add(ctx context.Context, actorID uuid.UUID, as models.InvitationRole) error {
	return p.s.db.AddProjectMember(ctx, sqlc.AddProjectMemberParams{
		ProjectID: p.row.ID, ActorID: actorID, Role: role(as), Metadata: json.RawMessage("{}"),
	})
}
