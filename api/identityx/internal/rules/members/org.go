package members

import (
	"context"
	"errors"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
)

// Org is an organization. Nobody outside learns that it exists: every check
// answers them as if it didn't.
type Org struct {
	r  *Rules
	id uuid.UUID
}

func (r *Rules) Org(id uuid.UUID) Org { return Org{r, id} }

func (o Org) check(ctx context.Context, actorID uuid.UUID, atLeast role) error {
	return o.r.authz.CheckOrgOf(ctx, actorID, o.id, models.OrganizationRole(atLeast))
}

func (o Org) role(ctx context.Context, actorID uuid.UUID) (*role, error) {
	member, err := o.r.db.GetOrganizationMember(ctx, db.GetOrganizationMemberParams{ActorID: actorID, OrganizationID: o.id})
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
	org, err := o.r.db.GetOrganizationByID(ctx, o.id)
	if err != nil {
		return uuid.Nil(), err
	}
	return org.OwnerID, nil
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
