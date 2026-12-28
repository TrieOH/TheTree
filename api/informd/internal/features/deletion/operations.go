// Package deletion deletes forms, groups, namespaces and organizations: off at
// once, restorable for 30 days, and then erased. The four work the same.
package deletion

import (
	"context"
	"errors"
	"time"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/gen/jobs"
	"Informd/internal/features/audit_log"
	"Informd/internal/features/notifications"
	"Informd/internal/features/webhooks"
	"Informd/internal/rules/authz"
	"Informd/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	kitjobs "github.com/TrieOH/ts/kit/jobs"
)

const daysKept = 30 // as in db/queries/deletion.sql

type Deps struct {
	DB     *db.DB
	Authz  *authz.Service
	Audit  *audit_log.Log
	Queue  *jobs.Queue
	Events *webhooks.Emitter
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) Jobs() kitjobs.List {
	return kitjobs.List{kitjobs.Daily("deletion.erase", o.Erase)}
}

// Erase deletes for good what was deleted 30 days ago. A mistake here can't be
// undone, so all of it goes in one transaction or none.
func (o *Operations) Erase(ctx context.Context) error {
	return o.DB.WithTx(ctx, func(ctx context.Context) error {
		for _, erase := range []func(context.Context) error{o.DB.ForgetErased, o.DB.EraseForms, o.DB.EraseGroups, o.DB.EraseNamespaces, o.DB.EraseOrganizations} {
			err := erase(ctx)
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// deletable is something the caller may delete or restore. Only the owner may
// for what stands on its own, and the admins for what is in a namespace.
func (o *Operations) deletable(ctx context.Context, at models.Place) (*models.Deletable, error) {
	role := models.RoleOwner
	if at.GroupID != nil {
		role = models.RoleAdmin
	}
	if at.FormID != nil {
		form, err := o.DB.GetFormByID(ctx, *at.FormID)
		if err != nil {
			return nil, err
		}
		if form.NamespaceID != nil {
			role = models.RoleAdmin
		}
	}
	err := o.Authz.AtDeleted(ctx, at, role)
	if err != nil {
		return nil, err
	}
	return o.DB.GetDeletable(ctx, db.GetDeletableParams{OrganizationID: at.OrganizationID, NamespaceID: at.NamespaceID, GroupID: at.GroupID, FormID: at.FormID})
}

func (o *Operations) preview(ctx context.Context, at models.Place) (*models.Deletion, error) {
	thing, err := o.deletable(ctx, at)
	if err != nil {
		return nil, err
	}
	deletion, err := o.DB.CountContents(ctx, db.CountContentsParams{OrganizationID: at.OrganizationID, NamespaceID: at.NamespaceID, GroupID: at.GroupID, FormID: at.FormID})
	if err != nil {
		return nil, err
	}
	from := time.Now()
	if thing.DeletedAt != nil {
		from = *thing.DeletedAt
	}
	deletion.ErasedAt = from.AddDate(0, 0, daysKept)
	return deletion, nil
}

func (o *Operations) delete(ctx context.Context, at models.Place) error {
	thing, err := o.deletable(ctx, at)
	if err != nil {
		return err
	}
	if thing.DeletedAt != nil || thing.InsideDeleted {
		return errs.ErrDeleted
	}
	now := time.Now().UTC().Truncate(time.Microsecond) // as exact as the database keeps it
	err = o.change(ctx, at, thing, models.AuditDeleted, models.EventFormDeleted, nil, &now)
	if err != nil {
		return err
	}
	notifications.Queued(ctx, o.Queue.NotificationPlace(ctx, models.PlaceNotice{Place: at,
		Kind: models.NotificationDeleted, ReferenceID: at.ID(), Occasion: now.Format(time.DateTime), Details: models.NotificationDetails{Name: thing.Name}}))
	return nil
}

func (o *Operations) restore(ctx context.Context, at models.Place) error {
	thing, err := o.deletable(ctx, at)
	if err != nil {
		return err
	}
	switch {
	case thing.DeletedAt == nil || thing.DeletedAt.Before(time.Now().AddDate(0, 0, -daysKept)):
		return errs.ErrNotDeleted
	case thing.InsideDeleted:
		return errs.ErrRestoreOutside
	}
	return o.change(ctx, at, thing, models.AuditRestored, models.EventFormRestored, thing.DeletedAt, nil)
}

// change turns a place and what is inside of it off or on. Only what was so
// since the same moment changes with it.
func (o *Operations) change(ctx context.Context, at models.Place, thing *models.Deletable, action models.AuditAction, told string, was, becomes *time.Time) error {
	event := new(audit_log.At(at, audit_log.Event{Action: action, Target: new(at.ID()), After: audit_log.Fields{"name": thing.Name}}))
	var outbox webhooks.Outbox
	err := o.Audit.Change(ctx, o.DB, event, func(ctx context.Context) error {
		err := errors.Join(
			o.DB.SetOrganizationsDeleted(ctx, db.SetOrganizationsDeletedParams{Becomes: becomes, Was: was, OrganizationID: at.OrganizationID}),
			o.DB.SetNamespacesDeleted(ctx, db.SetNamespacesDeletedParams{Becomes: becomes, Was: was, OrganizationID: at.OrganizationID, NamespaceID: at.NamespaceID}),
			o.DB.SetGroupsDeleted(ctx, db.SetGroupsDeletedParams{Becomes: becomes, Was: was, OrganizationID: at.OrganizationID, NamespaceID: at.NamespaceID, GroupID: at.GroupID}),
			o.DB.SetFormsDeleted(ctx, db.SetFormsDeletedParams{
				Becomes: becomes, Was: was, OrganizationID: at.OrganizationID, NamespaceID: at.NamespaceID, GroupID: at.GroupID, FormID: at.FormID,
			}),
		)
		if err != nil || at.FormID == nil {
			return err
		}
		return o.Events.Save(ctx, &outbox, models.WebhookEvent{Type: told, FormID: at.FormID})
	})
	if err == nil {
		o.Events.Send(ctx, outbox)
	}
	return err
}

func (o *Operations) ListMyDeleted(ctx context.Context, caller *idx.Identity) ([]models.DeletedThing, error) {
	return o.DB.ListDeletedOf(ctx, caller.Sub.ID)
}
