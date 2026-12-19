// Package organizations is the organizations feature: its repo, handlers and
// operations. Build wires it.
package organizations

import (
	"IdentityX/errs"
	"IdentityX/internal/authz"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/handles"
	"IdentityX/models"
	"IdentityX/ports"
	"context"
	"errors"
	"lib/jsonschema"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/validator"
)

type Deps struct {
	Actors   ports.ActorRepo
	Orgs     ports.OrganizationRepo
	Profiles ports.ProfileRepo
	Schemas  ports.ProfileSchemaRepo
	Authz    *authz.Service
	// Tx opens the transactions multi-step writes run in; threaded
	// from boot, no package-level runner.
	Tx database.TxRunner
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func validateVisibility(v models.ProfileVisibility) error {
	if v != models.ProfileVisibilityPublic && v != models.ProfileVisibilityPrivate {
		return errs.ErrInvalidProfileVisibility
	}
	return nil
}

func (o *Operations) AddOrganizationMember(ctx context.Context, payload models.AddOrganizationMemberInput) error {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return err
	}

	// Granting owner takes an owner; admins grant member and admin.
	// CheckOrg runs first so non-members and non-existent orgs take the
	// exact same single-query path and return 404.
	minRole := models.OrganizationRoleAdmin
	if payload.Role == models.OrganizationRoleOwner {
		minRole = models.OrganizationRoleOwner
	}
	err = o.Authz.CheckOrg(ctx, payload.OrganizationID, minRole)
	if err != nil {
		return err
	}

	actor, err := o.Actors.GetByEmail(ctx, payload.ActorEmail, nil)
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

	_, err = o.Actors.GetByID(ctx, actor.ID)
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
		ActorID:        actor.ID,
		OrganizationID: payload.OrganizationID,
		Role:           payload.Role,
	}

	return o.Orgs.AddMember(ctx, newMember)
}

func (o *Operations) CreateOrganization(ctx context.Context, in models.CreateOrganizationInput) (*models.Organization, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	vis := models.ProfileVisibilityPrivate
	if in.Visibility != nil {
		err = validateVisibility(*in.Visibility)
		if err != nil {
			return nil, err
		}
		vis = *in.Visibility
	}

	org := &models.Organization{
		OwnerID:    ident.Sub.ID,
		Name:       in.Name,
		Slug:       in.Slug,
		PfpURL:     in.PfpURL,
		Visibility: vis,
	}
	err = validator.Validate(org)
	if err != nil {
		return nil, err
	}
	err = handles.Validate(org.Slug)
	if err != nil {
		return nil, err
	}

	var created *models.Organization
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		created, err = o.Orgs.Create(ctx, *org)
		if err != nil {
			return err
		}

		owner := models.OrganizationMember{
			ActorID:        ident.Sub.ID,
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

func (o *Operations) GetOrganization(ctx context.Context, organizationID uuid.UUID) (*models.Organization, error) {
	err := o.Authz.CheckOrg(ctx, organizationID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}
	return o.Orgs.GetByID(ctx, organizationID)
}

func (o *Operations) UpdateOrganization(ctx context.Context, in models.UpdateOrganizationInput) (*models.Organization, error) {
	err := o.Authz.CheckOrg(ctx, in.OrganizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}

	if in.Slug != nil {
		err = handles.Validate(*in.Slug)
		if err != nil {
			return nil, err
		}
	}
	if in.Visibility != nil {
		err = validateVisibility(*in.Visibility)
		if err != nil {
			return nil, err
		}
	}

	var updated *models.Organization
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		updated, err = o.Orgs.Update(ctx, in)
		return err
	})
	if err != nil {
		return nil, err
	}

	httpcache.Purge(ctx, cachetags.Org(in.OrganizationID), cachetags.ProfilesByHandle)
	return updated, nil
}

func (o *Operations) UpsertOrganizationProfile(ctx context.Context, in models.UpsertOrganizationProfileInput) (*models.OrganizationProfile, error) {
	err := o.Authz.CheckOrg(ctx, in.OrganizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}

	schema, err := o.Schemas.Get(ctx, models.ProfileSchemaScopeOrganization, nil)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return nil, err
	}

	version := 1
	if err == nil && schema != nil && schema.Active {
		verr := jsonschema.Validate(schema.Schema, in.Profile)
		if verr != nil {
			return nil, &errs.ProfileSchemaViolationError{Err: verr}
		}
		version = schema.Version
	}

	updated, err := o.Profiles.UpdateOrgProfile(ctx, models.OrganizationProfile{
		OrganizationID: in.OrganizationID,
		PfpURL:         in.PfpURL,
		Profile:        in.Profile,
		SchemaVersion:  version,
		Outdated:       false,
	})
	if err != nil {
		return nil, err
	}

	httpcache.Purge(ctx, cachetags.Org(in.OrganizationID), cachetags.ProfilesByHandle)
	return updated, nil
}

func (o *Operations) ListMyOrganizations(ctx context.Context) ([]models.MyOrganization, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	return o.Orgs.ListMine(ctx, ident.Sub.ID)
}

func (o *Operations) ListOrganizationMembers(ctx context.Context, organizationID uuid.UUID) (members []models.OrganizationMember, err error) {
	err = o.Authz.CheckOrg(ctx, organizationID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}

	members, err = o.Orgs.ListMembers(ctx, organizationID)
	if err != nil {
		return nil, err
	}

	return members, nil
}

func (o *Operations) RemoveOrganizationMember(ctx context.Context, payload models.RemoveOrganizationMemberInput) error {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return err
	}

	// CheckOrg runs first so non-members and non-existent orgs take the
	// exact same single-query path and return 404.
	err = o.Authz.CheckOrg(ctx, payload.OrganizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return err
	}

	actor, err := o.Actors.GetByEmail(ctx, payload.ActorEmail, nil)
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

	member, err := o.Orgs.GetMember(ctx, actor.ID, org.ID)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return err
	}
	if err != nil {
		return errs.ErrNotOrgMember
	}

	// Removing an admin or an owner takes an owner.
	if member.Role != models.OrganizationRoleMember {
		err = o.Authz.CheckOrg(ctx, org.ID, models.OrganizationRoleOwner)
		if err != nil {
			return err
		}
	}

	return o.Orgs.RemoveMember(ctx, actor.ID, payload.OrganizationID)
}
