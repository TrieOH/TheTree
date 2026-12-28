package forms

import (
	"context"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/features/audit_log"
	"Informd/internal/features/files"
	"Informd/internal/features/tags"
	"Informd/internal/features/webhooks"
	"Informd/internal/rules/authz"
	"Informd/internal/rules/respondents"
	"Informd/models"
)

type Deps struct {
	DB     *db.DB
	Authz  *authz.Service
	Audit  *audit_log.Log
	People *respondents.Service
	Files  *files.Operations
	Events *webhooks.Emitter
	AppURL string
	// Accounts gives someone back what went with their closed account.
	Accounts interface {
		Returned(ctx context.Context, userID uuid.UUID) error
	}
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) GetForm(ctx context.Context, formID uuid.UUID) (*models.Form, error) {
	_, err := o.Authz.Form(ctx, formID, models.RoleMember)
	if err != nil {
		return nil, err
	}
	form, err := o.DB.GetFormByID(ctx, formID)
	return o.one(ctx, form, err)
}

func (o *Operations) CreateForm(ctx context.Context, body models.CreateFormInput) (*models.Form, error) {
	caller, err := o.Authz.Caller(ctx)
	if err != nil {
		return nil, err
	}
	form := db.CreateFormParams{CreatedBy: caller.ID, NamespaceID: body.NamespaceID, GroupID: body.GroupID, Name: body.Title, Status: models.FormStatusDraft, Draft: models.Definition{Pages: []models.FormPage{}}, Settings: models.FormSettings{Audience: models.AudienceAnyone}}
	if body.GroupID != nil {
		group, err := o.DB.GetGroupByID(ctx, *body.GroupID)
		if err != nil {
			return nil, err
		}
		if body.NamespaceID != nil && *body.NamespaceID != group.NamespaceID {
			return nil, errs.ErrGroupOfAnotherNamespace
		}
		form.NamespaceID = &group.NamespaceID
	}
	switch {
	case form.NamespaceID == nil && caller.Key != nil:
		return nil, errs.ErrKeyNeedsPlace
	case form.NamespaceID == nil:
		form.OwnerID = &caller.ID
	default:
		_, err := o.Authz.At(ctx, destination(form.NamespaceID, form.GroupID), models.RoleAdmin)
		if err != nil {
			return nil, err
		}
	}

	event := audit_log.Event{Action: models.AuditFormCreated, NamespaceID: form.NamespaceID, GroupID: form.GroupID, After: audit_log.Fields{"name": body.Title}}
	var created *models.Form
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) (err error) {
		created, err = o.DB.CreateForm(ctx, form)
		if err != nil {
			return err
		}
		event.FormID, event.Target = &created.ID, &created.ID
		if form.NamespaceID != nil {
			return nil // its members reach the form through their namespace role
		}
		return o.DB.AddMember(ctx, db.AddMemberParams{FormID: &created.ID, UserID: caller.ID, Role: models.RoleOwner})

	})
	return created, err
}

// destination is where a form goes: its group, or else its namespace.
func destination(namespaceID, groupID *uuid.UUID) models.Place {
	if groupID != nil {
		return models.Place{GroupID: groupID}
	}
	return models.Place{NamespaceID: namespaceID}
}

// MoveForm takes a form to another namespace or group. Whoever moves their own
// form gives it to the namespace, and stays as one of its admins.
func (o *Operations) MoveForm(ctx context.Context, formID uuid.UUID, body models.MoveFormInput) (*models.Form, error) {
	if (body.NamespaceID == nil) == (body.GroupID == nil) {
		return nil, errs.ErrMoveNeedsOnePlace
	}
	_, err := o.Authz.Form(ctx, formID, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	before, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return nil, err
	}
	if before.OwnerID != nil {
		_, err = o.Authz.Form(ctx, formID, models.RoleOwner)
		if err != nil {
			return nil, err
		}
	}
	_, err = o.Authz.At(ctx, destination(body.NamespaceID, body.GroupID), models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	namespaceID := body.NamespaceID
	if body.GroupID != nil {
		group, err := o.DB.GetGroupByID(ctx, *body.GroupID)
		if err != nil {
			return nil, err
		}
		namespaceID = &group.NamespaceID
	}

	event := audit_log.Event{
		Action: models.AuditFormMoved, FormID: &formID, Target: &formID,
		Before: audit_log.Fields{"namespace_id": before.NamespaceID, "group_id": before.GroupID},
		After:  audit_log.Fields{"namespace_id": namespaceID, "group_id": body.GroupID},
	}
	var moved *models.Form
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) (err error) {
		moved, err = Rehome(ctx, o.DB, before, models.Place{NamespaceID: body.NamespaceID, GroupID: body.GroupID})
		return err
	})
	return moved, err
}

// Rehome puts a form in another namespace or group, in the transaction of
// whoever calls it, who checked that it may. Whoever owned it stays as an admin.
func Rehome(ctx context.Context, queries *db.DB, before *models.Form, to models.Place) (*models.Form, error) {
	namespaceID := to.NamespaceID
	if to.GroupID != nil {
		group, err := queries.GetGroupByID(ctx, *to.GroupID)
		if err != nil {
			return nil, err
		}
		namespaceID = &group.NamespaceID
	}
	of, err := tags.Of(ctx, queries, before.ID)
	if err != nil {
		return nil, err
	}
	moved, err := queries.UpdateFormPlace(ctx, db.UpdateFormPlaceParams{ID: before.ID, NamespaceID: namespaceID, GroupID: to.GroupID})
	if err != nil {
		return nil, err
	}
	// Tags belong to the place, so the form gets the same ones there.
	moved.Tags, err = tags.Put(ctx, queries, moved, tags.Refs(of[before.ID]))
	if err != nil {
		return nil, err
	}
	err = tags.Move(ctx, queries, moved)
	if err != nil || before.OwnerID == nil {
		return moved, err
	}
	_, err = queries.UpdateMemberRole(ctx, db.UpdateMemberRoleParams{FormID: &before.ID, UserID: *before.OwnerID, Role: models.RoleAdmin})
	return moved, err
}

func (o *Operations) GetFormResponseCount(ctx context.Context, formID uuid.UUID) (int, error) {
	_, err := o.Authz.Form(ctx, formID, models.RoleMember)
	if err != nil {
		return 0, err
	}

	n, err := o.DB.CountFormResponses(ctx, formID)
	return int(n), err
}

func (o *Operations) ListMyForms(ctx context.Context, f models.FormFilter) ([]models.Form, error) {
	return o.list(ctx, f, false)
}

func (o *Operations) ListMyArchivedForms(ctx context.Context, f models.FormFilter) ([]models.Form, error) {
	return o.list(ctx, f, true)
}

func (o *Operations) list(ctx context.Context, f models.FormFilter, archived bool) ([]models.Form, error) {
	forms := db.ListFormsParams{Archived: archived, TagID: f.TagID, ExternalTagID: f.ExternalTagID}
	switch {
	case f.GroupID != nil:
		_, err := o.Authz.Group(ctx, *f.GroupID, models.RoleMember)
		if err != nil {
			return nil, err
		}
		forms.GroupID = f.GroupID
	case f.NamespaceID != nil:
		_, err := o.Authz.Namespace(ctx, *f.NamespaceID, models.RoleMember)
		if err != nil {
			return nil, err
		}
		forms.NamespaceID = f.NamespaceID
	default:
		caller, err := o.Authz.Caller(ctx)
		if err != nil {
			return nil, err
		}
		if caller.Key != nil {
			return nil, errs.ErrKeyNeedsPlace
		}
		err = o.Accounts.Returned(ctx, caller.ID)
		if err != nil {
			return nil, err
		}
		forms.OwnerID = &caller.ID
	}
	list, err := o.DB.ListForms(ctx, forms)
	if err != nil {
		return nil, err
	}
	return o.tagged(ctx, list)
}
