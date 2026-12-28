package models

import "uuid"

// @ A section of a form.
type Step struct {
	ID          uuid.UUID `json:"id"`
	FormID      uuid.UUID `json:"form_id"     validate:"required"`
	Title       string    `json:"title"       validate:"required,max=255"`
	Description *string   `json:"description"`
	// @ Ordering hint (1-based).
	PositionHint int `json:"position_hint" validate:"required,gte=1"`
}

// @ Entry for bulk step editing.
type UpdateStepRequest struct {
	Description  *string   `json:"description"   example:"Tell us about yourself."`
	ID           uuid.UUID `json:"id"            validate:"required"               example:"3fa85f64-5717-4562-b3fc-2c963f66afa6"`
	PositionHint Position  `json:"position_hint" validate:"required"               example:"1"`
	Title        string    `json:"title"         validate:"required,max=255"       example:"Personal Info"`
}

// @ Request body for step creation.
type CreateFormStepInput struct {
	FormID       uuid.UUID `json:"-"`
	Title        string    `json:"title"         validate:"required,max=255"       example:"Personal Info"`
	Description  *string   `json:"description"   example:"Tell us about yourself."`
	PositionHint Position  `json:"position_hint" validate:"required"               example:"1"`
}
