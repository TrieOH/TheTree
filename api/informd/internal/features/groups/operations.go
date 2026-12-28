// Package groups is the groups feature's operations.
package groups

import (
	"context"
	"uuid"

	"Informd/gen/db"
	"Informd/internal/features/audit_log"
	"Informd/internal/rules/authz"
	"Informd/models"
)

type Deps struct {
	DB    *db.DB
	Authz *authz.Service
	Audit *audit_log.Log
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListGroups(ctx context.Context, namespaceID uuid.UUID, externalID *string) ([]models.Group, error) {
	_, err := o.Authz.Namespace(ctx, namespaceID, models.RoleMember)
	if err != nil {
		return nil, err
	}
	return o.DB.ListGroupsByNamespace(ctx, db.ListGroupsByNamespaceParams{NamespaceID: namespaceID, ExternalID: externalID})
}

func (o *Operations) CreateGroup(ctx context.Context, namespaceID uuid.UUID, body models.CreateGroupInput) (*models.Group, error) {
	_, err := o.Authz.Namespace(ctx, namespaceID, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	event := audit_log.Event{Action: models.AuditGroupCreated, NamespaceID: &namespaceID, After: audit_log.Fields{"name": body.Name}}
	var created *models.Group
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) (err error) {
		created, err = o.DB.CreateGroup(ctx, db.CreateGroupParams{NamespaceID: namespaceID, ExternalID: body.ExternalID, Name: body.Name})
		if err != nil {
			return err
		}
		event.GroupID, event.Target = &created.ID, &created.ID
		return nil
	})
	return created, err
}

func (o *Operations) GetGroup(ctx context.Context, groupID uuid.UUID) (*models.Group, error) {
	_, err := o.Authz.Group(ctx, groupID, models.RoleMember)
	if err != nil {
		return nil, err
	}
	return o.DB.GetGroupByID(ctx, groupID)
}

func (o *Operations) UpdateGroup(ctx context.Context, groupID uuid.UUID, body models.UpdateGroupInput) (*models.Group, error) {
	before, err := o.GetGroup(ctx, groupID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Group(ctx, groupID, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	event := audit_log.Event{
		Action: models.AuditGroupChanged, GroupID: &groupID, NamespaceID: &before.NamespaceID, Target: &groupID,
		Before: audit_log.Fields{"name": before.Name, "external_id": before.ExternalID},
	}
	var after *models.Group
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) (err error) {
		after, err = o.DB.PatchGroup(ctx, db.PatchGroupParams{ID: groupID, Name: body.Name, SetExternalID: body.ExternalID.Set, ExternalID: body.ExternalID.Value})
		if err != nil {
			return err
		}
		event.After = audit_log.Fields{"name": after.Name, "external_id": after.ExternalID}
		return nil
	})
	return after, err
}

// MoveGroup takes a group to another namespace, with its forms and people. It
// changes both, so it takes an admin of both.
func (o *Operations) MoveGroup(ctx context.Context, groupID uuid.UUID, body models.MoveGroupInput) (*models.Group, error) {
	before, err := o.GetGroup(ctx, groupID)
	if err != nil {
		return nil, err
	}
	for _, namespaceID := range []uuid.UUID{before.NamespaceID, body.NamespaceID} {
		_, err = o.Authz.Namespace(ctx, namespaceID, models.RoleAdmin)
		if err != nil {
			return nil, err
		}
	}
	event := audit_log.Event{
		Action: models.AuditGroupMoved, GroupID: &groupID, NamespaceID: &body.NamespaceID, Target: &groupID,
		Before: audit_log.Fields{"namespace_id": before.NamespaceID}, After: audit_log.Fields{"namespace_id": body.NamespaceID},
	}
	var moved *models.Group
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) (err error) {
		moved, err = o.DB.UpdateGroupNamespace(ctx, db.UpdateGroupNamespaceParams{ID: groupID, NamespaceID: body.NamespaceID})
		return err
	})
	return moved, err
}
