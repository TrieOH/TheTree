package forms

import (
	"context"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/features/audit_log"
	"Informd/internal/features/tags"
	"Informd/internal/rules/authz"
	"Informd/models"
)

// tagged fills in the tags of some forms.
func (o *Operations) tagged(ctx context.Context, forms []models.Form) ([]models.Form, error) {
	ids := make([]uuid.UUID, len(forms))
	for i := range forms {
		ids[i] = forms[i].ID
	}
	of, err := tags.Of(ctx, o.DB, ids...)
	if err != nil {
		return nil, err
	}
	for i := range forms {
		forms[i].Tags = of[forms[i].ID]
	}
	return forms, nil
}

// one fills in the tags of a form that was just read or changed.
func (o *Operations) one(ctx context.Context, form *models.Form, err error) (*models.Form, error) {
	if err != nil {
		return nil, err
	}
	forms, err := o.tagged(ctx, []models.Form{*form})
	if err != nil {
		return nil, err
	}
	return &forms[0], nil
}

func (o *Operations) RenameForm(ctx context.Context, formID uuid.UUID, body models.RenameFormInput) (*models.Form, error) {
	before, err := o.manage(ctx, formID)
	if err != nil {
		return nil, err
	}
	event := audit_log.Event{
		Action: models.AuditFormRenamed, FormID: &formID, Target: &formID,
		Before: audit_log.Fields{"name": before.Title}, After: audit_log.Fields{"name": body.Title},
	}
	var form *models.Form
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		form, err = o.DB.UpdateFormTitle(ctx, db.UpdateFormTitleParams{ID: formID, Name: body.Title})
		return err
	})
	return o.one(ctx, form, err)
}

// manage is a form the caller is an admin of.
func (o *Operations) manage(ctx context.Context, formID uuid.UUID) (*models.Form, error) {
	_, err := o.Authz.Form(ctx, formID, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.GetFormByID(ctx, formID)
}

func (o *Operations) SetFormTags(ctx context.Context, formID uuid.UUID, body models.SetFormTagsInput) (*models.Form, error) {
	form, err := o.manage(ctx, formID)
	if err != nil {
		return nil, err
	}
	err = o.DB.WithTx(ctx, func(ctx context.Context) error {
		form.Tags, err = tags.Put(ctx, o.DB, form, body.Tags)
		return err
	})
	o.edited(ctx, formID, err)
	return form, err
}

// edited records an everyday change of a form, whether it went through or not.
func (o *Operations) edited(ctx context.Context, formID uuid.UUID, err error) {
	event := audit_log.Event{Action: models.AuditFormEdited, FormID: &formID, Target: &formID}
	if err != nil {
		o.Audit.FailedIf(ctx, err, event)
		return
	}
	o.Audit.Observe(ctx, event)
}

// DuplicateForm copies what a form asks into a new one next to it. The copy
// has its tags, and none of its responses, versions or people.
func (o *Operations) DuplicateForm(ctx context.Context, formID uuid.UUID, body models.DuplicateFormInput) (*models.Form, error) {
	caller, err := o.Authz.Caller(ctx)
	if err != nil {
		return nil, err
	}
	form, err := o.GetForm(ctx, formID)
	if err != nil {
		return nil, err
	}
	if form.NamespaceID == nil {
		// A copy of someone's own form is the caller's.
		form.OwnerID = &caller.ID
	} else {
		_, err = o.Authz.At(ctx, destination(form.NamespaceID, form.GroupID), models.RoleAdmin)
		if err != nil {
			return nil, err
		}
	}
	if body.Title != nil {
		form.Title = *body.Title
	}
	var copied *models.Form
	err = o.DB.WithTx(ctx, func(ctx context.Context) error {
		copied, err = o.duplicate(ctx, caller, form, tags.Refs(form.Tags))
		return err
	})
	return copied, err
}

// duplicate makes the copy, in a transaction. form says where it goes and
// what it's called.
func (o *Operations) duplicate(ctx context.Context, caller *authz.Caller, form *models.Form, refs []models.TagRef) (*models.Form, error) {
	draft, err := o.DB.GetDraft(ctx, form.ID)
	if err != nil {
		return nil, err
	}
	copied, err := o.DB.CreateForm(ctx, db.CreateFormParams{
		NamespaceID: form.NamespaceID, GroupID: form.GroupID, OwnerID: form.OwnerID, CreatedBy: caller.ID,
		Name: form.Title, Status: models.FormStatusDraft, Draft: draft.Draft, Settings: form.Settings,
	})
	if err != nil {
		return nil, err
	}
	if form.OwnerID != nil {
		err = o.DB.AddMember(ctx, db.AddMemberParams{FormID: &copied.ID, UserID: *form.OwnerID, Role: models.RoleOwner})
		if err != nil {
			return nil, err
		}
	}
	copied.Tags, err = tags.Put(ctx, o.DB, copied, refs)
	if err != nil {
		return nil, err
	}
	return copied, o.Audit.Record(ctx, audit_log.Event{
		Action: models.AuditFormCreated, FormID: &copied.ID, Target: &copied.ID, After: audit_log.Fields{"name": copied.Title, "copy_of": form.ID},
	})
}

// maxCopies is how many forms can be copied at once.
const maxCopies = 200

// DuplicateGroupForms copies every form of a group with one tag, and gives the
// copies another in its place: last year's forms, for this year.
func (o *Operations) DuplicateGroupForms(ctx context.Context, groupID uuid.UUID, body models.DuplicateFormsInput) ([]models.Form, error) {
	caller, err := o.Authz.Group(ctx, groupID, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	forms, err := o.DB.ListForms(ctx, db.ListFormsParams{GroupID: &groupID, TagID: &body.FromTagID})
	if err != nil {
		return nil, err
	}
	switch {
	case len(forms) == 0:
		return nil, errs.ErrNoFormsWithTag
	case len(forms) > maxCopies:
		return nil, errs.ErrTooManyForms
	}
	forms, err = o.tagged(ctx, forms)
	if err != nil {
		return nil, err
	}
	copies := make([]models.Form, 0, len(forms))
	err = o.DB.WithTx(ctx, func(ctx context.Context) error {
		for i := range forms {
			refs := []models.TagRef{body.To}
			for _, tag := range forms[i].Tags {
				if tag.ID != body.FromTagID {
					refs = append(refs, tags.Refs([]models.Tag{tag})...)
				}
			}
			copied, err := o.duplicate(ctx, caller, &forms[i], refs)
			if err != nil {
				return err
			}
			copies = append(copies, *copied)
		}
		return nil
	})
	return copies, err
}

// UnarchiveForm takes a form back to the lists, closed.
func (o *Operations) UnarchiveForm(ctx context.Context, formID uuid.UUID) (*models.Form, error) {
	return o.changeStatus(ctx, formID, models.FormStatusArchived, models.AuditFormUnarchived, o.DB.CloseForm)
}
