// Package organizations is the organizations feature's operations.
package organizations

import (
	"context"
	"uuid"

	"Informd/gen/db"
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
		return o.DB.AddMember(ctx, db.AddMemberParams{OrganizationID: &created.ID, UserID: caller.Sub.ID, Role: models.RoleOwner})
	})
	return created, err
}

func (o *Operations) GetOrganization(ctx context.Context, organizationID uuid.UUID) (*models.Organization, error) {
	_, err := o.Authz.Organization(ctx, organizationID, models.RoleMember)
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
	_, err = o.Authz.Organization(ctx, organizationID, models.RoleAdmin)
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
