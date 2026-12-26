package members

import (
	"context"
	"errors"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
)

// Org is an organization. Nobody outside learns that it exists: every check
// answers them as if it didn't.
type Org struct {
	s  *Service
	id uuid.UUID
}

func (s *Service) Org(id uuid.UUID) Org { return Org{s, id} }

func (o Org) check(ctx context.Context, actorID uuid.UUID, atLeast role) error {
	return o.s.authz.CheckOrgOf(ctx, actorID, o.id, models.OrganizationRole(atLeast))
}

func (o Org) role(ctx context.Context, actorID uuid.UUID) (*role, error) {
	member, err := o.s.db.GetOrganizationMember(ctx, sqlc.GetOrganizationMemberParams{ActorID: actorID, OrganizationID: o.id})
	if errors.Is(err, database.ErrNotFound) {
		return nil, nil //nolint:nilnil // nil is no role
	}
	if err != nil {
		return nil, err
	}
	return new(role(member.Role)), nil
}

func (o Org) direct(ctx context.Context, actorID uuid.UUID) (*role, error) {
	return o.role(ctx, actorID)
}

func (o Org) mainOwner(ctx context.Context) (uuid.UUID, error) {
	org, err := o.s.db.GetOrganizationByID(ctx, o.id)
	if err != nil {
		return uuid.Nil(), err
	}
	return org.OwnerID, nil
}

func (o Org) drop(ctx context.Context, actorID uuid.UUID) error {
	return o.s.db.RemoveOrganizationMember(ctx, sqlc.RemoveOrganizationMemberParams{ActorID: actorID, OrganizationID: o.id})
}

//nolint:unparam // a project says the other one
func (o Org) where() (project, org *uuid.UUID) { return nil, &o.id }

func (o Org) setRole(ctx context.Context, actorID uuid.UUID, to role) (*models.OrganizationMember, error) {
	return o.s.db.UpdateOrganizationMemberRole(ctx, sqlc.UpdateOrganizationMemberRoleParams{Role: models.OrganizationRole(to), OrganizationID: o.id, ActorID: actorID})
}

func (o Org) event(what change, actorID uuid.UUID) audit.Event {
	action := map[change]models.AuditAction{
		removed: models.AuditOrganizationMemberRemoved, left: models.AuditOrganizationMemberLeft, roleChanged: models.AuditOrganizationMemberRoleChanged,
	}[what]
	return audit.Event{Action: action, Target: &actorID, OrganizationID: &o.id}
}

func (o Org) notMember(context.Context, uuid.UUID) error { return errs.ErrNotOrgMember }
func (o Org) noMemberToChange() error                    { return errs.ErrNotOrgMember }
func (o Org) cantRemoveSelf() error                      { return errs.ErrRemoveSelfFromOrg }
func (o Org) cantRemoveOwner() error                     { return errs.ErrRemoveOrgOwner }
func (o Org) cantDemoteOwner() error                     { return errs.ErrCannotDemoteOrgOwner }
func (o Org) ownerCantLeave() error                      { return errs.ErrOwnerCannotLeaveOrg }
func (o Org) cantLeave() error                           { return libauthz.ErrInsufficientRole } // gone since they were checked

// CheckOutside refuses somebody who is a member already.
func (o Org) CheckOutside(ctx context.Context, actorID uuid.UUID) error {
	has, err := o.role(ctx, actorID)
	if err == nil && has != nil {
		err = errs.ErrAlreadyOrgMember
	}
	return err
}

// Add makes somebody a member, in the caller's transaction.
func (o Org) Add(ctx context.Context, actorID uuid.UUID, as models.InvitationRole) error {
	return o.s.db.AddOrganizationMember(ctx, sqlc.AddOrganizationMemberParams{OrganizationID: o.id, ActorID: actorID, Role: models.OrganizationRole(as)})
}
