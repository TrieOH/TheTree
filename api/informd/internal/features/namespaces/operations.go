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

func (o *Operations) ListNamespaces(ctx context.Context, caller *idx.Identity) ([]models.Namespace, error) {
	ownNamespaces, err := o.DB.ListOwnedNamespaces(ctx, caller.Sub.ID)
	if err != nil {
		return nil, err
	}

	joinedNamespaces, err := o.DB.ListJoinedNamespaces(ctx, caller.Sub.ID)
	if err != nil {
		return nil, err
	}

	return append(ownNamespaces, joinedNamespaces...), nil
}

func (o *Operations) AddNamespaceMember(ctx context.Context, caller *idx.Identity, payload models.AddNamespaceMemberInput) error {
	if caller.Sub.ID == payload.UserID {
		return errs.ErrAddSelfToNamespace
	}

	namespace, err := o.DB.GetNamespaceByID(ctx, payload.NamespaceID)
	if err != nil {
		return err
	}

	if payload.UserID == namespace.OwnerID {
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

func (o *Operations) CreateNamespace(ctx context.Context, caller *idx.Identity, name string) (*models.Namespace, error) {
	event := audit_log.Event{Action: models.AuditNamespaceCreated, After: audit_log.Fields{"name": name}}
	var created *models.Namespace
	err := o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) (err error) {
		created, err = o.DB.CreateNamespace(ctx, db.CreateNamespaceParams{OwnerID: caller.Sub.ID, Name: name})
		if err != nil {
			return err
		}
		event.NamespaceID, event.Target = &created.ID, &created.ID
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

func (o *Operations) RemoveNamespaceMember(ctx context.Context, payload models.RemoveNamespaceMemberInput) error {
	namespace, err := o.DB.GetNamespaceByID(ctx, payload.NamespaceID)
	if err != nil {
		return err
	}

	_, err = o.Authz.Namespace(ctx, payload.NamespaceID, models.NamespaceMemberRoleAdmin)
	if err != nil {
		return err
	}

	if payload.UserID == namespace.OwnerID {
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
