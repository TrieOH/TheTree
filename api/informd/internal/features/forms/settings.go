package forms

import (
	"context"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/features/audit_log"
	"Informd/models"

	"github.com/TrieOH/ts/kit/fielderr"
	"github.com/TrieOH/ts/kit/validator"
)

// SetFormSettings changes how a form is answered. Whoever answered an
// anonymous form was promised that nobody is told, and whoever answered
// another knows they are named, so that can't change after the first response.
func (o *Operations) SetFormSettings(ctx context.Context, formID uuid.UUID, body models.FormSettings) (*models.Form, error) {
	_, err := o.Authz.Form(ctx, formID, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	problems := body.Problems()
	if len(problems) > 0 {
		return nil, &validator.Error{Fields: problems}
	}
	event := audit_log.Event{Action: models.AuditFormSettings, FormID: &formID, Target: &formID}
	var form *models.Form
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		form, err = o.DB.LockForm(ctx, formID)
		if err != nil {
			return err
		}
		if body.Audience == models.AudienceApp && form.NamespaceID == nil {
			return &validator.Error{Fields: []fielderr.Field{{Field: "audience", Message: "no app reaches a form of your own; move it to a namespace first"}}}
		}
		if body.Anonymous != form.Settings.Anonymous {
			err = o.mayChangeAnonymity(ctx, form, body.Anonymous)
			if err != nil {
				return err
			}
		}
		event.Before, event.After = settingFields(form.Settings), settingFields(body)
		form, err = o.DB.SetFormSettings(ctx, db.SetFormSettingsParams{ID: formID, Settings: body})
		return err
	})
	return o.one(ctx, form, err)
}

func (o *Operations) mayChangeAnonymity(ctx context.Context, form *models.Form, anonymous bool) error {
	count, err := o.DB.CountFormResponses(ctx, form.ID)
	if err != nil {
		return err
	}
	if count > 0 {
		return errs.ErrAnonymityIsSettled
	}
	if !anonymous || form.Version == nil {
		return nil // the next publish checks the questions
	}
	version, err := o.DB.GetFormVersion(ctx, db.GetFormVersionParams{FormID: form.ID, Number: *form.Version})
	if err != nil {
		return err
	}
	if len(version.Definition.Reveals()) > 0 {
		return errs.ErrFormReveals
	}
	return nil
}

func settingFields(s models.FormSettings) audit_log.Fields {
	return audit_log.Fields{"audience": s.Audience, "once": s.Once, "anonymous": s.Anonymous, "editable": s.Editable, "opens_at": s.OpensAt, "closes_at": s.ClosesAt, "max_responses": s.MaxResponses, "email_copy": s.EmailCopy}
}
