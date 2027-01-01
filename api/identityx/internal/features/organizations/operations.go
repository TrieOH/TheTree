package organizations

import (
	"context"
	"errors"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/internal/features/audit_log"
	"IdentityX/internal/features/transfers"
	"IdentityX/internal/rules/authz"
	"IdentityX/internal/rules/members"
	"IdentityX/models"
	"lib/jsonschema"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/fielderr"
	"github.com/TrieOH/ts/kit/validator"
)

type Deps struct {
	Members *members.Rules
	DB      *db.DB
	Authz   *authz.Service
	Audit   *audit_log.Log
	// Transfers hands the organization to another owner.
	Transfers *transfers.Operations
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// orgFields is the organization as the audit log compares it.
func orgFields(org *models.Organization) audit_log.Fields {
	return audit_log.Fields{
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
	err = models.CheckHandle(org.Slug)
	if err != nil {
		return nil, err
	}

	event := audit_log.Event{Action: models.AuditOrganizationCreated}
	var created *models.Organization
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		created, err = o.DB.CreateOrganization(ctx, db.CreateOrganizationParams{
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
		return o.DB.AddOrganizationMember(ctx, db.AddOrganizationMemberParams{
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
	updated, err := o.DB.UpdateOrganization(ctx, db.UpdateOrganizationParams{
		Name:       in.Name,
		ID:         in.OrganizationID,
		Slug:       (*string)(in.Slug),
		Visibility: (*string)(in.Visibility),
		SetPfpUrl:  in.PfpURL.Set, PfpUrl: (*string)(in.PfpURL.Value),
	})
	if err != nil {
		return nil, err
	}
	o.Audit.Observe(ctx, audit_log.Event{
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

	schema, err := o.DB.GetProfileSchema(ctx, db.GetProfileSchemaParams{Scope: models.ProfileSchemaScopeOrganization, ProjectID: nil})
	if err != nil {
		return nil, err
	}

	version := 1
	if schema != nil && schema.Active {
		err = jsonschema.Validate(schema.Schema, in.Profile)
		if invalid, ok := errors.AsType[*jsonschema.InvalidError](err); ok {
			return nil, fielderr.Wrap(errs.ErrProfileSchemaViolation, invalid.Fields("profile")...)
		}
		if err != nil {
			return nil, err
		}
		version = schema.Version
	}

	updated, err := o.DB.UpdateOrganizationProfile(ctx, db.UpdateOrganizationProfileParams{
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
	o.Audit.Observe(ctx, audit_log.Event{
		Action: models.AuditOrganizationUpdated,
		Target: &in.OrganizationID,
		After:  audit_log.Fields{"profile": updated.Profile},
	})

	return updated, nil
}

func (o *Operations) ListMyOrganizations(ctx context.Context, caller *models.Identity) ([]models.MyOrganization, error) {
	return o.DB.ListMyOrganizations(ctx, caller.Sub.ID)
}

// ownedBy gives the organization to its main owner, and refuses anybody else.
func (o *Operations) ownedBy(ctx context.Context, caller *models.Identity, orgID uuid.UUID) (*models.Organization, error) {
	err := members.CheckMainOwner(ctx, caller, o.Members.Org(orgID))
	if err != nil {
		return nil, err
	}
	return o.DB.GetOrganizationByID(ctx, orgID)
}

// TransferOrganizationOwnership hands the organization over, or offers it to
// its new owner when they have the project agreement to accept.
func (o *Operations) TransferOrganizationOwnership(ctx context.Context, caller *models.Identity, in models.TransferOrganizationOwnershipInput) (*models.TransferredOrganization, error) {
	org, err := o.ownedBy(ctx, caller, in.OrganizationID)
	if err != nil {
		return nil, err
	}
	if in.NewOwnerID == caller.Sub.ID {
		return nil, errs.ErrCannotTransferToSelf
	}
	_, err = o.DB.GetOrganizationMember(ctx, db.GetOrganizationMemberParams{ActorID: in.NewOwnerID, OrganizationID: in.OrganizationID})
	if errors.Is(err, database.ErrNotFound) {
		return nil, errs.ErrNotOrgMember
	}
	if err != nil {
		return nil, err
	}

	return o.Transfers.StartOrganization(ctx, org, in.NewOwnerID)
}

func (o *Operations) DeleteOrganization(ctx context.Context, caller *models.Identity, organizationID uuid.UUID) error {
	org, err := o.ownedBy(ctx, caller, organizationID)
	if err != nil {
		return err
	}

	event := audit_log.Event{Action: models.AuditOrganizationDeleted, Target: &org.ID, Before: orgFields(org)}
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
