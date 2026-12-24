package organizations

import (
	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/authz"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/handles"
	"IdentityX/internal/profileschemas"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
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
	DB      *sqlc.DB
	Schemas *profileschemas.Store
	Authz   *authz.Service
	Audit   *audit.Log
	Tx      database.TxRunner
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

// requireMember is the actor's membership, or ErrNotOrgMember.
func (o *Operations) requireMember(ctx context.Context, actorID, orgID uuid.UUID) (*models.OrganizationMember, error) {
	member, err := o.DB.GetOrganizationMember(ctx, sqlc.GetOrganizationMemberParams{ActorID: actorID, OrganizationID: orgID})
	if errors.Is(err, database.ErrNotFound) {
		return nil, errs.ErrNotOrgMember
	}
	return member, err
}

// requirePrimaryOwner lets through only the one owner on the organization
// itself: members can also have the owner role. It gives the organization.
func (o *Operations) requirePrimaryOwner(ctx context.Context, caller *models.Identity, orgID uuid.UUID) (*models.Organization, error) {
	err := o.Authz.CheckOrg(ctx, orgID, models.OrganizationRoleOwner)
	if err != nil {
		return nil, err
	}
	org, err := o.DB.GetOrganizationByID(ctx, orgID)
	if err != nil {
		return nil, err
	}
	if caller.Sub.ID != org.OwnerID {
		return nil, libauthz.ErrInsufficientRole
	}
	return org, nil
}

func (o *Operations) CreateOrganization(ctx context.Context, caller *models.Identity, in models.CreateOrganizationInput) (*models.Organization, error) {
	vis := models.ProfileVisibilityPrivate
	if in.Visibility != nil {
		err := validateVisibility(*in.Visibility)
		if err != nil {
			return nil, err
		}
		vis = *in.Visibility
	}

	org := &models.Organization{
		OwnerID:    caller.Sub.ID,
		Name:       in.Name,
		Slug:       in.Slug,
		PfpURL:     in.PfpURL,
		Visibility: vis,
	}
	err := validator.Validate(org)
	if err != nil {
		return nil, err
	}
	err = handles.Validate(org.Slug)
	if err != nil {
		return nil, err
	}

	var created *models.Organization
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		created, err = o.DB.CreateOrganization(ctx, sqlc.CreateOrganizationParams{
			OwnerID:    &org.OwnerID,
			Name:       org.Name,
			Metadata:   org.Metadata,
			Slug:       org.Slug,
			PfpUrl:     org.PfpURL,
			Visibility: org.Visibility,
		})
		if err != nil {
			return err
		}
		err = o.DB.AddOrganizationMember(ctx, sqlc.AddOrganizationMemberParams{
			ActorID:        caller.Sub.ID,
			OrganizationID: created.ID,
			Role:           models.OrganizationRoleOwner,
		})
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
	return created, nil
}

func (o *Operations) GetOrganization(ctx context.Context, organizationID uuid.UUID) (*models.Organization, error) {
	err := o.Authz.CheckOrg(ctx, organizationID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}
	return o.DB.GetOrganizationByID(ctx, organizationID)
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

	before, err := o.DB.GetOrganizationByID(ctx, in.OrganizationID)
	if err != nil {
		return nil, err
	}
	updated, err := o.DB.UpdateOrganization(ctx, sqlc.UpdateOrganizationParams{
		Name:       in.Name,
		ID:         in.OrganizationID,
		Slug:       in.Slug,
		Visibility: (*string)(in.Visibility),
		PfpUrl:     in.PfpURL,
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

	updated, err := o.DB.UpdateOrganizationProfile(ctx, sqlc.UpdateOrganizationProfileParams{
		OrganizationID: &in.OrganizationID,
		Profile:        in.Profile,
		SchemaVersion:  version,
		Outdated:       false,
		PfpUrl:         in.PfpURL,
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

func (o *Operations) ListMyOrganizations(ctx context.Context, caller *models.Identity) ([]models.MyOrganization, error) {
	return o.DB.ListMyOrganizations(ctx, caller.Sub.ID)
}

func (o *Operations) ListOrganizationMembers(ctx context.Context, organizationID uuid.UUID) ([]models.OrganizationMember, error) {
	err := o.Authz.CheckOrg(ctx, organizationID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}

	return o.DB.ListOrganizationMembers(ctx, organizationID)
}

func (o *Operations) RemoveOrganizationMember(ctx context.Context, caller *models.Identity, payload models.RemoveOrganizationMemberInput) error {
	// CheckOrg runs first so non-members and non-existent orgs take the
	// exact same single-query path and return 404.
	err := o.Authz.CheckOrg(ctx, payload.OrganizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return err
	}

	actor, err := o.DB.GetActorByEmail(ctx, sqlc.GetActorByEmailParams{Email: payload.ActorEmail})
	if err != nil {
		return err
	}

	if caller.Sub.ID == actor.ID {
		return errs.ErrRemoveSelfFromOrg
	}

	org, err := o.DB.GetOrganizationByID(ctx, payload.OrganizationID)
	if err != nil {
		return err
	}
	if actor.ID == org.OwnerID {
		return errs.ErrRemoveOrgOwner
	}

	member, err := o.requireMember(ctx, actor.ID, org.ID)
	if err != nil {
		return err
	}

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
		err := o.DB.RemoveOrganizationMember(ctx, sqlc.RemoveOrganizationMemberParams{ActorID: member.ActorID, OrganizationID: member.OrganizationID})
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

func (o *Operations) UpdateOrganizationMemberRole(ctx context.Context, caller *models.Identity, in models.UpdateOrganizationMemberRoleInput) (*models.OrganizationMember, error) {
	err := o.Authz.CheckOrg(ctx, in.OrganizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}

	err = validateOrgRole(in.Role)
	if err != nil {
		return nil, err
	}

	if caller.Sub.ID == in.ActorID {
		return nil, errs.ErrCannotChangeOwnRole
	}

	org, err := o.DB.GetOrganizationByID(ctx, in.OrganizationID)
	if err != nil {
		return nil, err
	}
	if in.ActorID == org.OwnerID {
		return nil, errs.ErrCannotDemoteOrgOwner
	}

	member, err := o.requireMember(ctx, in.ActorID, in.OrganizationID)
	if err != nil {
		return nil, err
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
		updated, err = o.DB.UpdateOrganizationMemberRole(ctx, sqlc.UpdateOrganizationMemberRoleParams{Role: in.Role, OrganizationID: in.OrganizationID, ActorID: in.ActorID})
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

func (o *Operations) LeaveOrganization(ctx context.Context, caller *models.Identity, organizationID uuid.UUID) error {
	err := o.Authz.CheckOrg(ctx, organizationID, models.OrganizationRoleMember)
	if err != nil {
		return err
	}

	org, err := o.DB.GetOrganizationByID(ctx, organizationID)
	if err != nil {
		return err
	}
	if caller.Sub.ID == org.OwnerID {
		return errs.ErrOwnerCannotLeaveOrg
	}

	member, err := o.DB.GetOrganizationMember(ctx, sqlc.GetOrganizationMemberParams{ActorID: caller.Sub.ID, OrganizationID: organizationID})
	if err != nil {
		return err
	}
	return o.removeMember(ctx, models.AuditOrganizationMemberLeft, member)
}

func (o *Operations) TransferOrganizationOwnership(ctx context.Context, caller *models.Identity, in models.TransferOrganizationOwnershipInput) (*models.Organization, error) {
	org, err := o.requirePrimaryOwner(ctx, caller, in.OrganizationID)
	if err != nil {
		return nil, err
	}
	if in.NewOwnerID == caller.Sub.ID {
		return nil, errs.ErrCannotTransferToSelf
	}
	_, err = o.requireMember(ctx, in.NewOwnerID, in.OrganizationID)
	if err != nil {
		return nil, err
	}

	var updated *models.Organization
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.DB.TransferOrganizationOwnership(ctx, sqlc.TransferOrganizationOwnershipParams{OwnerID: in.NewOwnerID, ID: in.OrganizationID})
		if err != nil {
			return err
		}
		updated, err = o.DB.GetOrganizationByID(ctx, in.OrganizationID)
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

func (o *Operations) DeleteOrganization(ctx context.Context, caller *models.Identity, organizationID uuid.UUID) error {
	org, err := o.requirePrimaryOwner(ctx, caller, organizationID)
	if err != nil {
		return err
	}

	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		hasActive, err := o.DB.OrganizationHasActiveProjects(ctx, &organizationID)
		if err != nil {
			return err
		}
		if hasActive {
			return errs.ErrOrgHasActiveProjects
		}
		err = o.DB.SoftDeleteOrganization(ctx, organizationID)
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
