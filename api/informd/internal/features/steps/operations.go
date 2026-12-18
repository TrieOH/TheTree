// Package steps is the steps feature: its repo, handlers and operations.
// Build wires it.
package steps

import (
	"Informd/internal/authz"
	"Informd/models"
	"Informd/ports"
	"context"
	"uuid"

	"github.com/TrieOH/ts/kit/validator"
	"github.com/TrieOH/ts/kit/xslices"
)

type Deps struct {
	Forms      ports.FormsRepo
	Steps      ports.StepRepo
	Namespaces ports.NamespaceRepo
	Authz      *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) BulkEdit(ctx context.Context, formID uuid.UUID, payload []models.UpdateFormStepInput) error {
	_, err := o.Authz.Form(ctx, formID, models.FormMemberRoleAdmin)
	if err != nil {
		return err
	}

	steps := xslices.MapSlice(payload, models.UpdateFormStepInputToStep)
	return o.Steps.BulkEdit(ctx, steps)
}

// BulkEditSteps edits the form's steps through BulkEdit.
func (o *Operations) BulkEditSteps(ctx context.Context, formID uuid.UUID, body []models.UpdateStepRequest) error {
	payload := make([]models.UpdateFormStepInput, 0, len(body))
	for _, s := range body {
		payload = append(payload, models.UpdateFormStepInput{
			FormID:       formID,
			ID:           s.ID,
			Title:        s.Title,
			Description:  s.Description,
			PositionHint: s.PositionHint,
		})
	}
	return o.BulkEdit(ctx, formID, payload)
}

func (o *Operations) CreateStep(ctx context.Context, payload models.CreateFormStepInput) (*models.Step, error) {
	step := &models.Step{
		FormID:       payload.FormID,
		Title:        payload.Title,
		Description:  payload.Description,
		PositionHint: payload.PositionHint,
	}
	err := validator.Validate(step)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Form(ctx, payload.FormID, models.FormMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	created, err := o.Steps.Create(ctx, *step)
	if err != nil {
		return nil, err
	}

	return created, nil
}

func (o *Operations) ListSteps(ctx context.Context, formID uuid.UUID) ([]models.Step, error) {
	_, err := o.Authz.Form(ctx, formID, models.FormMemberRoleMember)
	if err != nil {
		return nil, err
	}

	return o.Steps.List(ctx, formID)
}
