package models

import "uuid"

// @ A section of a form.
type Step struct {
	ID          uuid.UUID `json:"id"`
	FormID      uuid.UUID `json:"form_id"     validate:"required"`
	Title       string    `json:"title"       validate:"required"`
	Description *string   `json:"description"`
	// @ Ordering hint (1-based).
	PositionHint int `json:"position_hint" validate:"required,gte=1"`
}

// @ Entry for bulk step editing.
type UpdateStepRequest struct {
	Description  *string   `json:"description"`
	ID           uuid.UUID `json:"id"            validate:"required"`
	PositionHint int       `json:"position_hint" validate:"required,min=1"`
	Title        string    `json:"title"         validate:"required"`
}

// @ Request body for step creation.
type CreateFormStepInput struct {
	FormID       uuid.UUID `json:"-"`
	Title        string    `json:"title"         validate:"required"`
	Description  *string   `json:"description"`
	PositionHint int       `json:"position_hint" validate:"required,min=1"`
}
