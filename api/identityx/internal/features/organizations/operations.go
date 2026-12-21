// Package organizations is the organizations feature: its repo, handlers and
// operations. Build wires it.
package organizations

import (
	"IdentityX/errs"
	"IdentityX/internal/audit"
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

	libauthz "github.com/TrieOH/ts/kit/authz"
)

type Deps struct {
	Actors   ports.ActorRepo
	Orgs     ports.OrganizationRepo
	Profiles ports.ProfileRepo
	Schemas  ports.ProfileSchemaRepo
	Authz    *authz.Service
	Audit    *audit.Log
	// Tx opens the transactions multi-step writes run in; threaded
	// from boot, no package-level runner.
	Tx database.TxRunner
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// orgFields is the organization as the audit log compares it.
func orgFields(org *models.Organization) audit.Fields {
	return audit.Fields{
		"name": org.Name, "slug": org.Slug, "visibility": org.Visibility,
		"pfp_url": org.PfpURL, "owner_id": org.OwnerID,
	}
}

func validateVisibility(v models.ProfileVisibility) error {
	if v != models.ProfileVisibilityPublic && v != models.ProfileVisibilityPrivate {
		return errs.ErrInvalidProfileVisibility
	}
	return nil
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

		err = o.Orgs.AddMember(ctx, owner)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, audit.Event{
			Action: models.AuditOrganizationCreated,
			Target: &created.ID,
			After:  orgFields(created),
		})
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

	before, err := o.Orgs.GetByID(ctx, in.OrganizationID)
	if err != nil {
		return nil, err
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
	o.Audit.Observe(ctx, audit.Event{
		Action: models.AuditOrganizationUpdated,
		Target: &updated.ID,
		Before: orgFields(before),
		After:  orgFields(updated),
	})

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
	// The profile is a free-form document, so the entry only says it was
	// written.
	o.Audit.Observe(ctx, audit.Event{
		Action: models.AuditOrganizationUpdated,
		Target: &in.OrganizationID,
		After:  audit.Fields{"profile": updated.Profile},
	})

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

	return o.removeMember(ctx, models.AuditOrganizationMemberRemoved, member)
}

// removeMember takes the member's role away and records it, together.
func (o *Operations) removeMember(ctx context.Context, action models.AuditAction, member *models.OrganizationMember) error {
	return o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.Orgs.RemoveMember(ctx, member.ActorID, member.OrganizationID)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, audit.Event{
			Action:         action,
			Target:         &member.ActorID,
			OrganizationID: &member.OrganizationID,
			Before:         audit.Fields{"role": member.Role},
		})
	})
}

func validateOrgRole(role models.OrganizationRole) error {
	switch role {
	case models.OrganizationRoleMember, models.OrganizationRoleAdmin, models.OrganizationRoleOwner:
		return nil
	default:
		return errs.ErrInvalidOrgRole
	}
}

func (o *Operations) UpdateOrganizationMemberRole(ctx context.Context, in models.UpdateOrganizationMemberRoleInput) (*models.OrganizationMember, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	err = o.Authz.CheckOrg(ctx, in.OrganizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}

	err = validateOrgRole(in.Role)
	if err != nil {
		return nil, err
	}

	if ident.Sub.ID == in.ActorID {
		return nil, errs.ErrCannotChangeOwnRole
	}

	org, err := o.Orgs.GetByID(ctx, in.OrganizationID)
	if err != nil {
		return nil, err
	}
	if in.ActorID == org.OwnerID {
		return nil, errs.ErrCannotDemoteOrgOwner
	}

	member, err := o.Orgs.GetMember(ctx, in.ActorID, in.OrganizationID)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return nil, err
	}
	if err != nil {
		return nil, errs.ErrNotOrgMember
	}

	if in.Role == models.OrganizationRoleOwner || member.Role == models.OrganizationRoleOwner {
		err = o.Authz.CheckOrg(ctx, in.OrganizationID, models.OrganizationRoleOwner)
		if err != nil {
			return nil, err
		}
	}

	var updated *models.OrganizationMember
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		updated, err = o.Orgs.UpdateMemberRole(ctx, in.ActorID, in.OrganizationID, in.Role)
		if err != nil || in.Role == member.Role {
			return err
		}
		return o.Audit.Record(ctx, audit.Event{
			Action:         models.AuditOrganizationMemberRoleChanged,
			Target:         &in.ActorID,
			OrganizationID: &in.OrganizationID,
			Before:         audit.Fields{"role": member.Role},
			After:          audit.Fields{"role": in.Role},
		})
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (o *Operations) LeaveOrganization(ctx context.Context, organizationID uuid.UUID) error {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return err
	}

	err = o.Authz.CheckOrg(ctx, organizationID, models.OrganizationRoleMember)
	if err != nil {
		return err
	}

	org, err := o.Orgs.GetByID(ctx, organizationID)
	if err != nil {
		return err
	}
	if ident.Sub.ID == org.OwnerID {
		return errs.ErrOwnerCannotLeaveOrg
	}

	member, err := o.Orgs.GetMember(ctx, ident.Sub.ID, organizationID)
	if err != nil {
		return err
	}
	return o.removeMember(ctx, models.AuditOrganizationMemberLeft, member)
}

func (o *Operations) TransferOrganizationOwnership(ctx context.Context, in models.TransferOrganizationOwnershipInput) (*models.Organization, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	err = o.Authz.CheckOrg(ctx, in.OrganizationID, models.OrganizationRoleOwner)
	if err != nil {
		return nil, err
	}

	org, err := o.Orgs.GetByID(ctx, in.OrganizationID)
	if err != nil {
		return nil, err
	}
	if ident.Sub.ID != org.OwnerID {
		return nil, libauthz.ErrInsufficientRole
	}
	if in.NewOwnerID == ident.Sub.ID {
		return nil, errs.ErrCannotTransferToSelf
	}

	_, err = o.Orgs.GetMember(ctx, in.NewOwnerID, in.OrganizationID)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return nil, err
	}
	if err != nil {
		return nil, errs.ErrNotOrgMember
	}

	var updated *models.Organization
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.Orgs.TransferOwnership(ctx, in.OrganizationID, in.NewOwnerID)
		if err != nil {
			return err
		}
		updated, err = o.Orgs.GetByID(ctx, in.OrganizationID)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, audit.Event{
			Action: models.AuditOrganizationTransferred,
			Target: &org.ID,
			Before: audit.Fields{"owner_id": org.OwnerID},
			After:  audit.Fields{"owner_id": in.NewOwnerID},
		})
	})
	if err != nil {
		return nil, err
	}

	httpcache.Purge(ctx, cachetags.Org(in.OrganizationID))
	return updated, nil
}

func (o *Operations) DeleteOrganization(ctx context.Context, organizationID uuid.UUID) error {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return err
	}

	err = o.Authz.CheckOrg(ctx, organizationID, models.OrganizationRoleOwner)
	if err != nil {
		return err
	}

	org, err := o.Orgs.GetByID(ctx, organizationID)
	if err != nil {
		return err
	}
	if ident.Sub.ID != org.OwnerID {
		return libauthz.ErrInsufficientRole
	}

	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		hasActive, err := o.Orgs.HasActiveProjects(ctx, organizationID)
		if err != nil {
			return err
		}
		if hasActive {
			return errs.ErrOrgHasActiveProjects
		}
		err = o.Orgs.SoftDelete(ctx, organizationID)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, audit.Event{
			Action: models.AuditOrganizationDeleted,
			Target: &org.ID,
			Before: orgFields(org),
		})
	})
	if err != nil {
		return err
	}

	httpcache.Purge(ctx, cachetags.Org(organizationID), cachetags.ProfilesByHandle)
	return nil
}
