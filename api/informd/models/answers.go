package models

import (
	"encoding/json"
	"time"
	"uuid"
)

type Answer struct {
	ID         uuid.UUID        `json:"id"`
	ResponseID uuid.UUID        `json:"response_id"`
	FieldID    *uuid.UUID       `json:"field_id"`
	Answer     *json.RawMessage `json:"answer"`
	AnsweredAt time.Time        `json:"answered_at"`
	UpdatedAt  *time.Time       `json:"updated_at"`
}

type SubmitAnswer struct {
	FieldID uuid.UUID       `json:"field_id" validate:"required"`
	Answer  *map[string]any `json:"answer"`
}

type SubmitResponseInput struct {
	FormID  uuid.UUID
	Email   *string
	Answers *[]SubmitAnswer
}
