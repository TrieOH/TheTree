package models

import (
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/types"
)

// @ What someone says is wrong with a form.
type Report struct {
	ID      uuid.UUID    `json:"id"`
	FormID  uuid.UUID    `json:"form_id"`
	Reason  ReportReason `json:"reason"`
	Details *string      `json:"details"`
	// @ Whom to answer, if they said so.
	Email     *string   `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

// @ `phishing` asks for passwords or card numbers, `impersonation` pretends to
// @ be someone else, and `sensitive_data` asks for health or other data that
// @ Informd's terms don't allow.
type ReportReason string

// @ The body of reportForm.
type ReportFormInput struct {
	Reason  ReportReason `json:"reason"  validate:"required,oneof=phishing impersonation sensitive_data offensive spam other" example:"phishing"`
	Details *string      `json:"details" validate:"omitempty,max=2000"                                                        example:"It asks for my bank password."`
	Email   *types.Email `json:"email"   example:"ana@example.com"`
}

// @ The body of blockForm.
type BlockFormInput struct {
	// @ The form's people read it.
	Reason string `json:"reason" validate:"required,max=1000" example:"It asks for passwords."`
}

type ReportPage = Page[Report]

// FormReported is the job that tells Informd's staff.
type FormReported struct {
	ReportID uuid.UUID `json:"report_id"`
	FormID   uuid.UUID `json:"form_id"`
}

// FormBlocked is the job that tells whoever made a form that it was blocked.
type FormBlocked struct {
	FormID uuid.UUID `json:"form_id"`
}
