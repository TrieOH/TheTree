package models

import "uuid"

type Step struct {
	ID           uuid.UUID `json:"id"`
	FormID       uuid.UUID `json:"form_id"       validate:"required"`
	Title        string    `json:"title"         validate:"required"`
	Description  *string   `json:"description"`
	PositionHint int       `json:"position_hint" validate:"required,gte=1"`
}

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
