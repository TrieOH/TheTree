package namespaces

import (
	"context"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/features/audit_log"
	"Informd/internal/rules/authz"
	"Informd/models"
)

type Deps struct {
	DB    *db.DB
	Authz *authz.Service
	Audit *audit_log.Log
	// Accounts gives someone back what went with their closed account.
	Accounts interface {
		Returned(ctx context.Context, userID uuid.UUID) error
	}
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListNamespaces(ctx context.Context, organizationID *uuid.UUID, externalID *string) ([]models.Namespace, error) {
	caller, err := o.Authz.Caller(ctx)
	if err != nil {
		return nil, err
	}
	if caller.Key == nil {
		err = o.Accounts.Returned(ctx, caller.ID)
		if err != nil {
			return nil, err
		}
	}
	return o.DB.ListNamespacesOf(ctx, db.ListNamespacesOfParams{CallerID: caller.ID, OrganizationID: organizationID, ExternalID: externalID})
}

func (o *Operations) CreateNamespace(ctx context.Context, body models.CreateNamespaceInput) (*models.Namespace, error) {
	caller, err := o.Authz.Caller(ctx)
	if err != nil {
		return nil, err
	}
	namespace := db.CreateNamespaceParams{OrganizationID: body.OrganizationID, ExternalID: body.ExternalID, Name: body.Name}
	switch {
	case body.OrganizationID == nil && caller.Key != nil:
		return nil, errs.ErrKeyNeedsPlace
	case body.OrganizationID == nil:
		namespace.OwnerID = &caller.ID
	default:
		_, err := o.Authz.Organization(ctx, *body.OrganizationID, models.RoleAdmin)
		if err != nil {
			return nil, err
		}
	}
	event := audit_log.Event{Action: models.AuditNamespaceCreated, OrganizationID: body.OrganizationID, After: audit_log.Fields{"name": body.Name}}
	var created *models.Namespace
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) (err error) {
		created, err = o.DB.CreateNamespace(ctx, namespace)
		if err != nil {
			return err
		}
		event.NamespaceID, event.Target = &created.ID, &created.ID
		if body.OrganizationID != nil {
			return nil // its admins reach it through the organization
		}
		return o.DB.AddMember(ctx, db.AddMemberParams{NamespaceID: &created.ID, UserID: caller.ID, Role: models.RoleOwner})

	})
	return created, err
}

func (o *Operations) GetNamespace(ctx context.Context, namespaceID uuid.UUID) (*models.Namespace, error) {
	_, err := o.Authz.Namespace(ctx, namespaceID, models.RoleMember)
	if err != nil {
		return nil, err
	}
	return o.DB.GetNamespaceByID(ctx, namespaceID)
}

func (o *Operations) UpdateNamespace(ctx context.Context, namespaceID uuid.UUID, body models.UpdateNamespaceInput) (*models.Namespace, error) {
	before, err := o.GetNamespace(ctx, namespaceID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Namespace(ctx, namespaceID, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	event := audit_log.Event{Action: models.AuditNamespaceChanged, NamespaceID: &namespaceID, Target: &namespaceID, Before: audit_log.Fields{"name": before.Name, "external_id": before.ExternalID}}
	var after *models.Namespace
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) (err error) {
		after, err = o.DB.PatchNamespace(ctx, db.PatchNamespaceParams{ID: namespaceID, Name: body.Name, SetExternalID: body.ExternalID.Set, ExternalID: body.ExternalID.Value})
		if err != nil {
			return err
		}
		event.After = audit_log.Fields{"name": after.Name, "external_id": after.ExternalID}
		return nil
	})
	return after, err
}
