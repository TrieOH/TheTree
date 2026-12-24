package namespaces

import (
	"Informd/errs"
	"Informd/internal/authz"
	"Informd/internal/sqlc"
	"Informd/models"
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/validator"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Deps struct {
	DB    *sqlc.DB
	Authz *authz.Service
	Tx    database.TxRunner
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

	_, err = o.DB.GetNamespaceMember(ctx, sqlc.GetNamespaceMemberParams{UserID: payload.UserID, NamespaceID: namespace.ID})
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return err
	}
	if err == nil {
		return errs.ErrAlreadyNamespaceMember
	}

	return o.DB.AddNamespaceMember(ctx, sqlc.AddNamespaceMemberParams{
		UserID:      payload.UserID,
		NamespaceID: payload.NamespaceID,
		Role:        payload.Role,
		AddedAt:     time.Now(),
		AddedBy:     caller.Sub.ID,
	})
}

func (o *Operations) CreateNamespace(ctx context.Context, caller *idx.Identity, name string) (*models.Namespace, error) {
	namespace := &models.Namespace{OwnerID: caller.Sub.ID, Name: name}
	err := validator.Validate(namespace)
	if err != nil {
		return nil, err
	}

	var created *models.Namespace
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		created, err = o.DB.CreateNamespace(ctx, sqlc.CreateNamespaceParams{OwnerID: namespace.OwnerID, Name: namespace.Name})
		if err != nil {
			return err
		}

		return o.DB.AddNamespaceMember(ctx, sqlc.AddNamespaceMemberParams{
			UserID:      caller.Sub.ID,
			NamespaceID: created.ID,
			Role:        models.NamespaceMemberRoleOwner,
			AddedAt:     time.Now(),
			AddedBy:     caller.Sub.ID,
		})
	})
	if err != nil {
		return nil, err
	}

	return created, nil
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

	member, err := o.DB.GetNamespaceMember(ctx, sqlc.GetNamespaceMemberParams{UserID: payload.UserID, NamespaceID: namespace.ID})
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return err
	}
	if err != nil {
		return errs.ErrNotNamespaceMember
	}

	if member.Role == models.NamespaceMemberRoleOwner {
		_, err = o.Authz.Namespace(ctx, payload.NamespaceID, models.NamespaceMemberRoleOwner)
		if err != nil {
			return err
		}
	}

	return o.DB.RemoveNamespaceMember(ctx, sqlc.RemoveNamespaceMemberParams{UserID: payload.UserID, NamespaceID: payload.NamespaceID})
}
