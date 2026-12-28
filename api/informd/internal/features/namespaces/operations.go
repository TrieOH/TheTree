package namespaces

import (
	"context"
	"time"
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

func (o *Operations) ListNamespaceMembers(ctx context.Context, namespaceID uuid.UUID) ([]models.NamespaceMember, error) {
	_, err := o.Authz.Namespace(ctx, namespaceID, models.NamespaceMemberRoleMember)
	if err != nil {
		return nil, err
	}

	return o.DB.ListNamespaceMembers(ctx, namespaceID)
}

func (o *Operations) ListNamespaces(ctx context.Context, caller *idx.Identity, organizationID *uuid.UUID, externalID *string) ([]models.Namespace, error) {
	return o.DB.ListNamespacesOf(ctx, db.ListNamespacesOfParams{UserID: caller.Sub.ID, OrganizationID: organizationID, ExternalID: externalID})
}

func (o *Operations) AddNamespaceMember(ctx context.Context, caller *idx.Identity, payload models.AddNamespaceMemberInput) error {
	if caller.Sub.ID == payload.UserID {
		return errs.ErrAddSelfToNamespace
	}

	namespace, err := o.DB.GetNamespaceByID(ctx, payload.NamespaceID)
	if err != nil {
		return err
	}

	if namespace.OwnerID != nil && payload.UserID == *namespace.OwnerID {
		return errs.ErrAddOwnerToNamespace
	}

	minRole := models.NamespaceMemberRoleAdmin
	if payload.Role == models.NamespaceMemberRoleOwner {
		minRole = models.NamespaceMemberRoleOwner
	}
	_, err = o.Authz.Namespace(ctx, payload.NamespaceID, minRole)
	if err != nil {
		return err
	}

	member, err := o.DB.GetNamespaceMember(ctx, db.GetNamespaceMemberParams{UserID: payload.UserID, NamespaceID: namespace.ID})
	if err != nil {
		return err
	}
	if member != nil {
		return errs.ErrAlreadyNamespaceMember
	}

	event := audit_log.Event{Action: models.AuditNamespaceMemberAdded, NamespaceID: &namespace.ID, Target: &payload.UserID, After: audit_log.Fields{"role": payload.Role}}
	return o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		return o.DB.AddNamespaceMember(ctx, db.AddNamespaceMemberParams{
			UserID:      payload.UserID,
			NamespaceID: payload.NamespaceID,
			Role:        payload.Role,
			AddedAt:     time.Now(),
			AddedBy:     caller.Sub.ID,
		})
	})
}

func (o *Operations) CreateNamespace(ctx context.Context, caller *idx.Identity, body models.CreateNamespaceInput) (*models.Namespace, error) {
	namespace := db.CreateNamespaceParams{OrganizationID: body.OrganizationID, ExternalID: body.ExternalID, Name: body.Name}
	if body.OrganizationID == nil {
		namespace.OwnerID = &caller.Sub.ID
	} else {
		_, err := o.Authz.Organization(ctx, *body.OrganizationID, models.OrganizationRoleAdmin)
		if err != nil {
			return nil, err
		}
	}
	event := audit_log.Event{Action: models.AuditNamespaceCreated, OrganizationID: body.OrganizationID, After: audit_log.Fields{"name": body.Name}}
	var created *models.Namespace
	err := o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) (err error) {
		created, err = o.DB.CreateNamespace(ctx, namespace)
		if err != nil {
			return err
		}
		event.NamespaceID, event.Target = &created.ID, &created.ID
		if body.OrganizationID != nil {
			return nil // its admins reach it through the organization
		}
		return o.DB.AddNamespaceMember(ctx, db.AddNamespaceMemberParams{
			UserID:      caller.Sub.ID,
			NamespaceID: created.ID,
			Role:        models.NamespaceMemberRoleOwner,
			AddedAt:     time.Now(),
			AddedBy:     caller.Sub.ID,
		})
	})
	return created, err
}

func (o *Operations) GetNamespace(ctx context.Context, namespaceID uuid.UUID) (*models.Namespace, error) {
	namespace, err := o.DB.GetNamespaceByID(ctx, namespaceID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Namespace(ctx, namespaceID, models.NamespaceMemberRoleMember)
	return namespace, err
}

func (o *Operations) UpdateNamespace(ctx context.Context, namespaceID uuid.UUID, body models.UpdateNamespaceInput) (*models.Namespace, error) {
	before, err := o.GetNamespace(ctx, namespaceID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Namespace(ctx, namespaceID, models.NamespaceMemberRoleAdmin)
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

func (o *Operations) RemoveNamespaceMember(ctx context.Context, payload models.RemoveNamespaceMemberInput) error {
	namespace, err := o.DB.GetNamespaceByID(ctx, payload.NamespaceID)
	if err != nil {
		return err
	}

	_, err = o.Authz.Namespace(ctx, payload.NamespaceID, models.NamespaceMemberRoleAdmin)
	if err != nil {
		return err
	}

	if namespace.OwnerID != nil && payload.UserID == *namespace.OwnerID {
		return errs.ErrRemoveNamespaceOwner
	}

	member, err := o.DB.GetNamespaceMember(ctx, db.GetNamespaceMemberParams{UserID: payload.UserID, NamespaceID: namespace.ID})
	if err != nil {
		return err
	}
	if member == nil {
		return errs.ErrNotNamespaceMember
	}

	if member.Role == models.NamespaceMemberRoleOwner {
		_, err = o.Authz.Namespace(ctx, payload.NamespaceID, models.NamespaceMemberRoleOwner)
		if err != nil {
			return err
		}
	}

	event := audit_log.Event{Action: models.AuditNamespaceMemberRemoved, NamespaceID: &namespace.ID, Target: &payload.UserID}
	return o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		return o.DB.RemoveNamespaceMember(ctx, db.RemoveNamespaceMemberParams{UserID: payload.UserID, NamespaceID: payload.NamespaceID})
	})
}
