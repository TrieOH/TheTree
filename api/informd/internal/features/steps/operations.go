package steps

import (
	"context"
	"uuid"

	"Informd/gen/db"
	"Informd/internal/features/audit_log"
	"Informd/internal/rules/authz"
	"Informd/models"

	"github.com/TrieOH/ts/kit/validator"
	"github.com/TrieOH/ts/kit/xslices"
)

type Deps struct {
	DB    *db.DB
	Authz *authz.Service
	Audit *audit_log.Log
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// edited records an edit of a form's questions, whether it went through or not.
func (o *Operations) edited(ctx context.Context, formID uuid.UUID, err error) {
	event := audit_log.Event{Action: models.AuditFormEdited, FormID: &formID, Target: &formID}
	if err != nil {
		o.Audit.FailedIf(ctx, err, event)
		return
	}
	o.Audit.Observe(ctx, event)
}

func (o *Operations) BulkEditSteps(ctx context.Context, formID uuid.UUID, body []models.UpdateStepRequest) (err error) {
	_, err = o.Authz.Form(ctx, formID, models.FormMemberRoleAdmin)
	if err != nil {
		return err
	}
	defer func() { o.edited(ctx, formID, err) }()

	return o.DB.BulkEditSteps(ctx, xslices.MapSlice(body, func(s models.UpdateStepRequest) db.BulkEditStepsParams {
		return db.BulkEditStepsParams{
			Title:        s.Title,
			Description:  s.Description,
			PositionHint: int(s.PositionHint),
			ID:           s.ID,
			FormID:       formID,
		}
	}))
}

func (o *Operations) CreateStep(ctx context.Context, payload models.CreateFormStepInput) (_ *models.Step, err error) {
	step := &models.Step{
		FormID:       payload.FormID,
		Title:        payload.Title,
		Description:  payload.Description,
		PositionHint: int(payload.PositionHint),
	}
	err = validator.Validate(step)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Form(ctx, payload.FormID, models.FormMemberRoleAdmin)
	if err != nil {
		return nil, err
	}
	defer func() { o.edited(ctx, payload.FormID, err) }()

	return o.DB.CreateStep(ctx, db.CreateStepParams{
		FormID:       step.FormID,
		Title:        step.Title,
		Description:  step.Description,
		PositionHint: step.PositionHint,
	})
}

func (o *Operations) ListSteps(ctx context.Context, formID uuid.UUID) ([]models.Step, error) {
	_, err := o.Authz.Form(ctx, formID, models.FormMemberRoleMember)
	if err != nil {
		return nil, err
	}

	return o.DB.ListStepsByFormID(ctx, formID)
}
