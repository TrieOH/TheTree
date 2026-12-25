package models

import (
	"github.com/TrieOH/ts/kit/values"

	"encoding/json"
	"time"
	"uuid"
)

// @ One answer to a field within a response.
type Answer struct {
	ID         uuid.UUID  `json:"id"`
	ResponseID uuid.UUID  `json:"response_id"`
	FieldID    *uuid.UUID `json:"field_id"`
	// @ The answer value; shape depends on the field type.
	Answer     *json.RawMessage `json:"answer"`
	AnsweredAt time.Time        `json:"answered_at"`
	UpdatedAt  *time.Time       `json:"updated_at"`
}

// @ One field answer in a submission.
type SubmitAnswer struct {
	FieldID uuid.UUID `json:"field_id" validate:"required" example:"3fa85f64-5717-4562-b3fc-2c963f66afa6"`
	// @ The answer value; shape depends on the field type.
	Answer *map[string]any `json:"answer" example:"{\"value\": \"Jane Doe\"}"`
}

// @ Request body for response submission.
type SubmitResponseInput struct {
	FormID uuid.UUID `json:"-"`
	// @ Responder email, used to identify/merge responses.
	Email   *values.Email   `json:"email"   example:"respondent@example.com"`
	Answers *[]SubmitAnswer `json:"answers" validate:"required"`
}
