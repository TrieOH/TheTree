// Package orgs is the orgs feature: its repo, handlers and operations. Build
// wires it.
package orgs

import (
	"context"
	"errors"
	"payssage/errs"
	"payssage/internal/authz"
	"payssage/models"
	"payssage/ports"
	"uuid"

	"github.com/TrieOH/ts/kit/database"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Deps struct {
	Orgs  ports.OrganizationRepo
	IDX   *idx.Client
	Authz *authz.Service
	// Tx opens the transactions multi-step writes run in; threaded
	// from boot, no package-level runner.
	Tx database.TxRunner
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) AddOrganizationMember(ctx context.Context, payload models.AddOrganizationMemberInput) error {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return err
	}

	actor, err := o.IDX.Actors.GetByEmail(ctx, payload.ActorEmail)
	if err != nil {
		return err
	}

	if ident.Sub.ID == actor.ID {
		return errs.ErrAddSelfToOrg
	}

	org, err := o.Orgs.GetByID(ctx, payload.OrganizationID)
	if err != nil {
		return err
	}

	if actor.ID == org.OwnerID {
		return errs.ErrAddOwnerToOrg
	}

	_, err = o.Authz.Org(ctx, org.ID, models.OrganizationRoleAdmin)
	if err != nil {
		return err
	}

	_, err = o.Orgs.GetMember(ctx, actor.ID, org.ID)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return err
	}
	if err == nil {
		return errs.ErrAlreadyOrgMember
	}

	newMember := models.OrganizationMember{
		MemberID:       actor.ID,
		OrganizationID: payload.OrganizationID,
		Role:           payload.Role,
	}

	return o.Orgs.AddMember(ctx, newMember)
}

func (o *Operations) CreateOrganization(ctx context.Context, in models.CreateOrganizationInput) (*models.Organization, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	org := models.Organization{
		OwnerID: ident.Sub.ID,
		Name:    in.Name,
		Slug:    in.Slug,
	}

	var created *models.Organization
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		created, err = o.Orgs.Create(ctx, org)
		if err != nil {
			return err
		}

		owner := models.OrganizationMember{
			MemberID:       ident.Sub.ID,
			OrganizationID: created.ID,
			Role:           models.OrganizationRoleOwner,
		}

		return o.Orgs.AddMember(ctx, owner)
	})
	if err != nil {
		return nil, err
	}

	return created, err
}

func (o *Operations) GetOrganizationMemberByEmail(ctx context.Context, memberEmail string, organizationID uuid.UUID) (*models.OrganizationMember, error) {
	_, err := o.Authz.Org(ctx, organizationID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}

	actor, err := o.IDX.Actors.GetByEmail(ctx, memberEmail)
	if err != nil {
		return nil, err
	}

	member, err := o.Orgs.GetMember(ctx, actor.ID, organizationID)
	if err != nil {
		return nil, err
	}

	return member, nil
}

func (o *Operations) GetOrganizationMemberByID(ctx context.Context, memberID, organizationID uuid.UUID) (*models.OrganizationMember, error) {
	_, err := o.Authz.Org(ctx, organizationID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}

	actor, err := o.IDX.Actors.GetByID(ctx, memberID)
	if err != nil {
		return nil, err
	}

	member, err := o.Orgs.GetMember(ctx, actor.ID, organizationID)
	if err != nil {
		return nil, err
	}

	return member, nil
}

func (o *Operations) ListOrganizationMembers(ctx context.Context, organizationID uuid.UUID) (members []models.OrganizationMember, err error) {
	_, err = o.Authz.Org(ctx, organizationID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}

	members, err = o.Orgs.ListMembers(ctx, organizationID)
	if err != nil {
		return nil, err
	}

	return members, nil
}

func (o *Operations) ListOrganizations(ctx context.Context) ([]models.Organization, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	ownOrgs, err := o.Orgs.ListOwned(ctx, ident.Sub.ID)
	if err != nil {
		return nil, err
	}

	joinedOrgs, err := o.Orgs.ListJoined(ctx, ident.Sub.ID)
	if err != nil {
		return nil, err
	}

	return append(ownOrgs, joinedOrgs...), nil
}

func (o *Operations) RemoveOrganizationMember(ctx context.Context, payload models.RemoveOrganizationMemberInput) error {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return err
	}

	actor, err := o.IDX.Actors.GetByEmail(ctx, payload.ActorEmail)
	if err != nil {
		return err
	}

	if ident.Sub.ID == actor.ID {
		return errs.ErrRemoveSelfFromOrg
	}

	org, err := o.Orgs.GetByID(ctx, payload.OrganizationID)
	if err != nil {
		return err
	}

	if actor.ID == org.OwnerID {
		return errs.ErrRemoveOrgOwner
	}

	_, err = o.Authz.Org(ctx, org.ID, models.OrganizationRoleAdmin)
	if err != nil {
		return err
	}

	_, err = o.Orgs.GetMember(ctx, actor.ID, org.ID)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return err
	}
	if err != nil {
		return errs.ErrNotOrgMember
	}

	return o.Orgs.RemoveMember(ctx, actor.ID, payload.OrganizationID)
}
