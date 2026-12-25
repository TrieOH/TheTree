package steps

import (
	"Informd/internal/authz"
	"Informd/internal/sqlc"
	"Informd/models"
	"context"
	"uuid"

	"github.com/TrieOH/ts/kit/validator"
	"github.com/TrieOH/ts/kit/xslices"
)

type Deps struct {
	DB    *sqlc.DB
	Authz *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) BulkEditSteps(ctx context.Context, formID uuid.UUID, body []models.UpdateStepRequest) error {
	_, err := o.Authz.Form(ctx, formID, models.FormMemberRoleAdmin)
	if err != nil {
		return err
	}
	return o.DB.BulkEditSteps(ctx, xslices.MapSlice(body, func(s models.UpdateStepRequest) sqlc.BulkEditStepsParams {
		return sqlc.BulkEditStepsParams{
			Title:        s.Title,
			Description:  s.Description,
			PositionHint: int(s.PositionHint),
			ID:           s.ID,
			FormID:       formID,
		}
	}))
}

func (o *Operations) CreateStep(ctx context.Context, payload models.CreateFormStepInput) (*models.Step, error) {
	step := &models.Step{
		FormID:       payload.FormID,
		Title:        payload.Title,
		Description:  payload.Description,
		PositionHint: int(payload.PositionHint),
	}
	err := validator.Validate(step)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Form(ctx, payload.FormID, models.FormMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	return o.DB.CreateStep(ctx, sqlc.CreateStepParams{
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
