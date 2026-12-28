package forms

import (
	"context"
	"uuid"

	"Informd/gen/errs"
	"Informd/internal/features/audit_log"
	"Informd/internal/features/webhooks"
	"Informd/models"
)

// told are the changes apps hear about.
var told = map[models.AuditAction]string{models.AuditFormOpened: models.EventFormOpened, models.AuditFormClosed: models.EventFormClosed}

// changeStatus takes a form from one status to another, and records it.
func (o *Operations) changeStatus(
	ctx context.Context, formID uuid.UUID, from models.FormStatus, action models.AuditAction, change func(context.Context, uuid.UUID) (*models.Form, error),
) (*models.Form, error) {
	_, err := o.Authz.Form(ctx, formID, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	event := audit_log.Event{Action: action, FormID: &formID, Target: &formID}
	var form *models.Form
	var outbox webhooks.Outbox
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		form, err = o.DB.LockForm(ctx, formID)
		if err != nil {
			return err
		}
		if form.Status != from {
			return &errs.WrongFormStatusError{FormStatus: string(form.Status)}
		}
		form, err = change(ctx, formID)
		if err != nil || told[action] == "" {
			return err
		}
		return o.Events.Save(ctx, &outbox, webhooks.OfForm(told[action], form))
	})
	if err == nil {
		o.Events.Send(ctx, outbox)
	}
	return o.one(ctx, form, err)
}

// OpenForm opens a closed form again. Publishing opens it the first time.
func (o *Operations) OpenForm(ctx context.Context, formID uuid.UUID) (*models.Form, error) {
	return o.changeStatus(ctx, formID, models.FormStatusClosed, models.AuditFormOpened, o.DB.OpenForm)
}

func (o *Operations) CloseForm(ctx context.Context, formID uuid.UUID) (*models.Form, error) {
	return o.changeStatus(ctx, formID, models.FormStatusOpen, models.AuditFormClosed, o.DB.CloseForm)
}

func (o *Operations) ArchiveForm(ctx context.Context, formID uuid.UUID) (*models.Form, error) {
	return o.changeStatus(ctx, formID, models.FormStatusClosed, models.AuditFormArchived, o.DB.ArchiveForm)
}
