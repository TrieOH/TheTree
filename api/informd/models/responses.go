package models

import (
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/types"
)

// @ One person's answers to a form.
type Response struct {
	ID     uuid.UUID `json:"id"`
	FormID uuid.UUID `json:"form_id"`
	// @ The version of the form they answered.
	Version    int         `json:"version"`
	Respondent *Respondent `json:"respondent"`
	// @ What they typed. Nothing proves it's theirs.
	Email *string `json:"email"`
	// @ By the question's ID.
	Answers Answers `json:"answers"`
	// @ Only the day, when the form is anonymous.
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

// @ The body of submitResponse.
type SubmitResponseInput struct {
	// @ The version that was answered. Left out, it's the current one.
	Version *int `json:"version"`
	// @ Not for an anonymous form.
	Email *types.Email `json:"email" example:"ana@example.com"`
	// @ Any text of yours that is new for each response, like a UUID. Sending
	// @ the same one again answers with the response that was already saved.
	IdempotencyKey *string `json:"idempotency_key" validate:"omitempty,min=16,max=100"`
	// @ By the question's ID. A select's answer is an option's ID, or a list of
	// @ them when it takes several.
	Answers Answers `json:"answers" validate:"required"`
}

type ResponsePage = Page[Response]
