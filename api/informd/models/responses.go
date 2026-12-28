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
	// @ What came with the link, by the hidden field\'s key.
	Hidden map[string]string `json:"hidden"`
	// @ Only the day, when the form is anonymous.
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	// @ When whoever answered last changed it. Null if they never did.
	EditedAt *time.Time `json:"edited_at"`
	// @ When one of the form's people last changed it. Null if nobody did.
	CorrectedAt *time.Time `json:"corrected_at"`
}

// @ What a response said before one of the form's people changed it.
type Correction struct {
	ID         uuid.UUID `json:"id"`
	ResponseID uuid.UUID `json:"response_id"`
	// @ The account or the app key that changed it.
	CorrectedBy uuid.UUID `json:"corrected_by"`
	// @ All the answers, as they were.
	Before    Answers   `json:"before"`
	CreatedAt time.Time `json:"created_at"`
}

// @ The body of correctResponse.
type CorrectResponseInput struct {
	// @ All of them: what isn't here is removed.
	Answers Answers `json:"answers" validate:"required"`
}

// @ A response, as the form's people see it.
type ReceivedResponse struct {
	Response

	// @ Whoever answered doesn't see them.
	Tags []Tag `json:"tags"`
}

// @ A response, as whoever sent it sees it.
type SentResponse struct {
	Response

	// @ What finds it again: send it as `X-Response-Token` to change the
	// @ answers, if the form allows it. Someone who is signed in or has their
	// @ own private link doesn't need it.
	Token string `json:"token"`
}

// @ Someone's own response, with what is needed to change it.
type MyResponse struct {
	SentResponse

	// @ What the version they answered asks.
	Asked Definition `json:"asked"`
}

// @ A response with all that is needed to show it.
type ResponseInFull struct {
	ReceivedResponse

	// @ What the version they answered asks.
	Asked Definition `json:"asked"`
	// @ The files in its answers.
	Files []File `json:"files"`
}

// @ The body of editMyResponse.
type EditMyResponseInput struct {
	// @ All of them: what isn't here is removed.
	Answers Answers `json:"answers" validate:"required"`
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
	// @ What came with the link, by the hidden field\'s key. What the form
	// @ doesn\'t have is left out.
	Hidden map[string]string `json:"hidden"`
}

// ResponseCopy is the job that sends someone what they answered.
type ResponseCopy struct {
	ResponseID uuid.UUID `json:"response_id"`
	To         string    `json:"to"`
}

// ResponseFilter says which of a form's responses to read. All of it has to
// match.
type ResponseFilter struct {
	// TagID is a tag, and ExternalTagID the app's own ID for one.
	TagID         *uuid.UUID
	ExternalTagID *string
	Since         *time.Time
	Until         *time.Time
	RespondentID  *string
	Email         *string
	// QuestionID on its own is whoever answered it, and with Answer, whoever
	// answered that.
	QuestionID *uuid.UUID
	Answer     *string
	Cursor     *uuid.UUID
	Limit      *int
}

type ResponsePage = Page[ReceivedResponse]
