package models

import (
	"uuid"

	"Informd/internal/sqlc"
)

type Step struct {
	ID           uuid.UUID `json:"id"`
	FormID       uuid.UUID `json:"form_id"       validate:"required"`
	Title        string    `json:"title"         validate:"required"`
	Description  *string   `json:"description"`
	PositionHint int       `json:"position_hint" validate:"required,gte=1"`
}

// UpdateStepRequest is one entry of a bulkEditSteps request body.
type UpdateStepRequest struct {
	Description  *string   `json:"description"`
	ID           uuid.UUID `json:"id"            validate:"required"`
	PositionHint int       `json:"position_hint" validate:"required"`
	Title        string    `json:"title"         validate:"required"`
}

type CreateFormStepInput struct {
	FormID       uuid.UUID `json:"form_id"`
	Title        string    `json:"title"`
	Description  *string   `json:"description"`
	PositionHint int       `json:"position_hint"`
}

func ToBulkEditStepsParams(s Step) sqlc.BulkEditStepsParams {
	return sqlc.BulkEditStepsParams{
		ID:           s.ID,
		FormID:       s.FormID,
		Title:        s.Title,
		Description:  s.Description,
		PositionHint: s.PositionHint,
	}
}

type UpdateFormStepInput struct {
	FormID       uuid.UUID
	ID           uuid.UUID
	Title        string
	Description  *string
	PositionHint int
}

func UpdateFormStepInputToStep(i UpdateFormStepInput) Step {
	return Step{
		ID:           i.ID,
		FormID:       i.FormID,
		Title:        i.Title,
		Description:  i.Description,
		PositionHint: i.PositionHint,
	}
}
