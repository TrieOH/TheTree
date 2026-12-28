package members

import (
	"context"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/models"
)

// Project is a project. Its organization's members are its members too, but
// their membership is the organization's: only a direct one is managed here.
type Project struct {
	r   *Rules
	row *models.Project
}

func (r *Rules) Project(project *models.Project) Project { return Project{r, project} }

func (p Project) check(ctx context.Context, actorID uuid.UUID, atLeast role) error {
	return p.r.authz.CheckProjectOf(ctx, actorID, p.row, atLeast)
}

func (p Project) role(ctx context.Context, actorID uuid.UUID) (*role, error) {
	return p.r.authz.ProjectRole(ctx, actorID, p.row)
}

func (p Project) direct(ctx context.Context, actorID uuid.UUID) (*role, error) {
	member, err := p.r.db.GetProjectMemberByID(ctx, db.GetProjectMemberByIDParams{ActorID: actorID, ProjectID: p.row.ID})
	if err != nil || member == nil {
		return nil, err
	}
	return &member.Role, nil
}

//nolint:unparam // an organization has to read its own
func (p Project) mainOwner(context.Context) (uuid.UUID, error) { return p.row.OwnerID, nil }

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
