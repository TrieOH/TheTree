package organizations

import (
	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/authz"
	"IdentityX/internal/features/transfers"
	"IdentityX/internal/handles"
	"IdentityX/internal/profileschemas"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"context"
	"errors"
	"lib/jsonschema"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/validator"

	libauthz "github.com/TrieOH/ts/kit/authz"
)

type Deps struct {
	DB      *sqlc.DB
	Schemas *profileschemas.Store
	Authz   *authz.Service
	Audit   *audit.Log
	// Transfers hands the organization to another owner.
	Transfers *transfers.Operations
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

// manageable is the member whose role the caller, at least an admin, wants to
// change or take away, if they may.
func (o *Operations) manageable(ctx context.Context, caller *models.Identity, actorID, orgID uuid.UUID) (*models.OrganizationMember, error) {
	member, err := o.requireMember(ctx, actorID, orgID)
	if err != nil {
		return nil, err
	}
	mine, err := o.requireMember(ctx, caller.Sub.ID, orgID)
	if err != nil {
		return nil, err
	}
	return member, authz.CheckManage(mine.Role, member.Role)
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
		Slug:       string(in.Slug),
		PfpURL:     (*string)(in.PfpURL),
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

	event := audit.Event{Action: models.AuditOrganizationCreated}
	var created *models.Organization
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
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
		event.Target, event.After = &created.ID, orgFields(created)
		return o.DB.AddOrganizationMember(ctx, sqlc.AddOrganizationMemberParams{
			ActorID:        caller.Sub.ID,
			OrganizationID: created.ID,
			Role:           models.OrganizationRoleOwner,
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
		err = in.Slug.Validate()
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
		Slug:       (*string)(in.Slug),
		Visibility: (*string)(in.Visibility),
		PfpUrl:     (*string)(in.PfpURL),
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

	return updated, nil
}

func (o *Operations) UpsertOrganizationProfile(ctx context.Context, in models.UpsertOrganizationProfileInput) (*models.OrganizationProfile, error) {
	err := o.Authz.CheckOrg(ctx, in.OrganizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}

	schema, err := o.Schemas.Get(ctx, models.ProfileSchemaScopeOrganization, nil)
	if err != nil {
		return nil, err
	}

	version := 1
	if schema != nil && schema.Active {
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
		PfpUrl:         (*string)(in.PfpURL),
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

	// An email without an account is one of nobody here, and answers the same.
	actor, err := o.DB.GetActorByEmail(ctx, sqlc.GetActorByEmailParams{Email: string(payload.ActorEmail)})
	if errors.Is(err, database.ErrNotFound) {
		return errs.ErrNotOrgMember
	}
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

	member, err := o.manageable(ctx, caller, actor.ID, org.ID)
	if err != nil {
		return err
	}

	return o.removeMember(ctx, models.AuditOrganizationMemberRemoved, member)
}

// removeMember takes the member's role away and records it, together.
func (o *Operations) removeMember(ctx context.Context, action models.AuditAction, member *models.OrganizationMember) error {
	event := audit.Event{
		Action:         action,
		Target:         &member.ActorID,
		OrganizationID: &member.OrganizationID,
		Before:         audit.Fields{"role": member.Role},
	}
	return o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		return o.DB.RemoveOrganizationMember(ctx, sqlc.RemoveOrganizationMemberParams{ActorID: member.ActorID, OrganizationID: member.OrganizationID})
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

	member, err := o.manageable(ctx, caller, in.ActorID, in.OrganizationID)
	if err != nil {
		return nil, err
	}
	// Nobody gives a role above their own.
	err = o.Authz.CheckOrg(ctx, in.OrganizationID, in.Role)
	if err != nil {
		return nil, err
	}

	return o.DB.InTx(ctx, func(ctx context.Context) (*models.OrganizationMember, error) {
		updated, err := o.DB.UpdateOrganizationMemberRole(ctx, sqlc.UpdateOrganizationMemberRoleParams{Role: in.Role, OrganizationID: in.OrganizationID, ActorID: in.ActorID})
		if err != nil || in.Role == member.Role {
			return updated, err
		}
		return updated, o.Audit.Record(ctx, audit.Event{
			Action:         models.AuditOrganizationMemberRoleChanged,
			Target:         &in.ActorID,
			OrganizationID: &in.OrganizationID,
			Before:         audit.Fields{"role": member.Role},
			After:          audit.Fields{"role": in.Role},
		})
	})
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

// TransferOrganizationOwnership hands the organization over, or offers it to
// its new owner when they have the project agreement to accept.
func (o *Operations) TransferOrganizationOwnership(ctx context.Context, caller *models.Identity, in models.TransferOrganizationOwnershipInput) (*models.TransferredOrganization, error) {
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

	return o.Transfers.StartOrganization(ctx, org, in.NewOwnerID)
}

func (o *Operations) DeleteOrganization(ctx context.Context, caller *models.Identity, organizationID uuid.UUID) error {
	org, err := o.requirePrimaryOwner(ctx, caller, organizationID)
	if err != nil {
		return err
	}

	event := audit.Event{Action: models.AuditOrganizationDeleted, Target: &org.ID, Before: orgFields(org)}
	return o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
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
		return o.Transfers.CancelOf(ctx, nil, &organizationID)
	})
}
