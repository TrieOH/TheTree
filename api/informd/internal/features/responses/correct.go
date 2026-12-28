package responses

import (
	"context"
	"uuid"

	"Informd/gen/db"
	"Informd/internal/features/audit_log"
	"Informd/internal/features/webhooks"
	"Informd/models"

	"github.com/TrieOH/ts/kit/validator"
)

// CorrectResponse changes what someone answered. What was there before stays
// next to it, for the form's people, and whoever answered sees that it was
// changed.
func (o *Operations) CorrectResponse(ctx context.Context, formID, responseID uuid.UUID, body models.CorrectResponseInput) (*models.ReceivedResponse, error) {
	caller, err := o.Authz.Caller(ctx)
	if err != nil {
		return nil, err
	}
	response, err := o.response(ctx, formID, responseID, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	version, err := o.DB.GetFormVersion(ctx, db.GetFormVersionParams{FormID: formID, Number: response.Version})
	if err != nil {
		return nil, err
	}
	way, problems := version.Definition.CheckAnswers(body.Answers)
	if len(problems) > 0 {
		return nil, &validator.Error{Fields: problems}
	}
	if !way.Answers.Same(response.Answers) {
		response, err = o.correct(ctx, caller.ID, response, way)
		if err != nil {
			return nil, err
		}
	}
	received, err := o.received(ctx, *response)
	if err != nil {
		return nil, err
	}
	return &received[0], nil
}

func (o *Operations) correct(ctx context.Context, by uuid.UUID, response *models.Response, way models.Way) (corrected *models.Response, err error) {
	files, err := o.newFiles(ctx, response, way)
	if err != nil {
		return nil, err
	}
	form, err := o.DB.GetFormByID(ctx, response.FormID)
	if err != nil {
		return nil, err
	}
	var outbox webhooks.Outbox
	event := audit_log.Event{Action: models.AuditResponseCorrected, FormID: &response.FormID, Target: &response.ID}
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		before, err := o.DB.LockResponse(ctx, response.ID)
		if err != nil {
			return err
		}
		err = o.DB.AddCorrection(ctx, db.AddCorrectionParams{ResponseID: response.ID, CorrectedBy: by, Before: before.Answers})
		if err != nil {
			return err
		}
		err = o.swapFiles(ctx, response.ID, files)
		if err != nil {
			return err
		}
		corrected, err = o.DB.CorrectAnswers(ctx, db.CorrectAnswersParams{ID: response.ID, Answers: way.Answers})
		if err != nil {
			return err
		}
		return o.Events.Save(ctx, &outbox, webhooks.OfResponse(models.EventResponseCorrected, form, response.ID, nil))
	})
	if err != nil {
		return nil, err
	}
	o.Events.Send(ctx, outbox)
	return corrected, nil
}

func (o *Operations) ListCorrections(ctx context.Context, formID, responseID uuid.UUID) ([]models.Correction, error) {
	_, err := o.response(ctx, formID, responseID, models.RoleMember)
	if err != nil {
		return nil, err
	}
	return o.DB.ListCorrections(ctx, responseID)
}

// DeleteResponse erases a response and its corrections at once. The daily job
// deletes its files.
func (o *Operations) DeleteResponse(ctx context.Context, formID, responseID uuid.UUID) error {
	_, err := o.response(ctx, formID, responseID, models.RoleAdmin)
	if err != nil {
		return err
	}
	form, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return err
	}
	var outbox webhooks.Outbox
	event := audit_log.Event{Action: models.AuditResponseDeleted, FormID: &formID, Target: &responseID}
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		err := o.DB.DeleteResponse(ctx, responseID)
		if err != nil {
			return err
		}
		return o.Events.Save(ctx, &outbox, webhooks.OfResponse(models.EventResponseDeleted, form, responseID, nil))
	})
	if err == nil {
		o.Events.Send(ctx, outbox)
	}
	return err
}
