// Package organizations is the organizations feature's operations.
package organizations

import (
	"context"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/features/audit_log"
	"Informd/internal/rules/authz"
	"Informd/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Deps struct {
	DB    *db.DB
	Authz *authz.Service
	Audit *audit_log.Log
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListOrganizations(ctx context.Context, caller *idx.Identity) ([]models.Organization, error) {
	return o.DB.ListOrganizationsOf(ctx, caller.Sub.ID)
}

func (o *Operations) CreateOrganization(ctx context.Context, caller *idx.Identity, body models.OrganizationInput) (*models.Organization, error) {
	event := audit_log.Event{Action: models.AuditOrganizationCreated, After: audit_log.Fields{"name": body.Name}}
	var created *models.Organization
	err := o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) (err error) {
		created, err = o.DB.CreateOrganization(ctx, db.CreateOrganizationParams{OwnerID: caller.Sub.ID, Name: body.Name})
		if err != nil {
			return err
		}
		event.OrganizationID, event.Target = &created.ID, &created.ID
		return o.DB.AddOrganizationMember(ctx, db.AddOrganizationMemberParams{
			OrganizationID: created.ID, UserID: caller.Sub.ID, Role: models.OrganizationRoleOwner,
		})
	})
	return created, err
}

func (o *Operations) GetOrganization(ctx context.Context, organizationID uuid.UUID) (*models.Organization, error) {
	_, err := o.Authz.Organization(ctx, organizationID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}
	return o.DB.GetOrganizationByID(ctx, organizationID)
}

func (o *Operations) RenameOrganization(ctx context.Context, organizationID uuid.UUID, body models.OrganizationInput) (*models.Organization, error) {
	before, err := o.GetOrganization(ctx, organizationID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Organization(ctx, organizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	event := audit_log.Event{
		Action: models.AuditOrganizationRenamed, OrganizationID: &organizationID, Target: &organizationID,
		Before: audit_log.Fields{"name": before.Name}, After: audit_log.Fields{"name": body.Name},
	}
	var renamed *models.Organization
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) (err error) {
		renamed, err = o.DB.UpdateOrganizationName(ctx, db.UpdateOrganizationNameParams{ID: organizationID, Name: body.Name})
		return err
	})
	return renamed, err
}

func (o *Operations) ListOrganizationMembers(ctx context.Context, organizationID uuid.UUID) ([]models.OrganizationMember, error) {
	_, err := o.Authz.Organization(ctx, organizationID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}
	return o.DB.ListOrganizationMembers(ctx, organizationID)
}

// other is a member the caller, an admin, may change or remove. Another admin
// is up to the owner.
func (o *Operations) other(ctx context.Context, organizationID, userID uuid.UUID) (*models.OrganizationMember, error) {
	ident, err := o.Authz.Organization(ctx, organizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	if ident.Sub.ID == userID {
		return nil, errs.ErrOwnMembership
	}
	member, err := o.DB.GetOrganizationMember(ctx, db.GetOrganizationMemberParams{OrganizationID: organizationID, UserID: userID})
	if err != nil {
		return nil, err
	}
	switch {
	case member == nil:
		return nil, errs.ErrNotAnOrganizationMember
	case member.Role == models.OrganizationRoleOwner:
		return nil, errs.ErrOrganizationOwnerStays
	case member.Role == models.OrganizationRoleAdmin:
		_, err = o.Authz.Organization(ctx, organizationID, models.OrganizationRoleOwner)
	}
	return member, err
}

func (o *Operations) SetOrganizationMemberRole(ctx context.Context, organizationID, userID uuid.UUID, body models.SetOrganizationMemberRoleInput) (*models.OrganizationMember, error) {
	before, err := o.other(ctx, organizationID, userID)
	if err != nil {
		return nil, err
	}
	event := audit_log.Event{
		Action: models.AuditOrganizationMemberRole, OrganizationID: &organizationID, Target: &userID,
		Before: audit_log.Fields{"role": before.Role}, After: audit_log.Fields{"role": body.Role},
	}
	var member *models.OrganizationMember
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) (err error) {
		member, err = o.DB.UpdateOrganizationMemberRole(ctx, db.UpdateOrganizationMemberRoleParams{OrganizationID: organizationID, UserID: userID, Role: body.Role})
		return err
	})
	return member, err
}

func (o *Operations) RemoveOrganizationMember(ctx context.Context, organizationID, userID uuid.UUID) error {
	_, err := o.other(ctx, organizationID, userID)
	if err != nil {
		return err
	}
	return o.remove(ctx, organizationID, userID)
}

func (o *Operations) remove(ctx context.Context, organizationID, userID uuid.UUID) error {
	event := audit_log.Event{Action: models.AuditOrganizationMemberRemoved, OrganizationID: &organizationID, Target: &userID}
	return o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		return o.DB.DeleteOrganizationMember(ctx, db.DeleteOrganizationMemberParams{OrganizationID: organizationID, UserID: userID})
	})
}

func (o *Operations) LeaveOrganization(ctx context.Context, caller *idx.Identity, organizationID uuid.UUID) error {
	organization, err := o.GetOrganization(ctx, organizationID)
	if err != nil {
		return err
	}
	if organization.OwnerID == caller.Sub.ID {
		return errs.ErrOrganizationOwnerStays
	}
	return o.remove(ctx, organizationID, caller.Sub.ID)
}
