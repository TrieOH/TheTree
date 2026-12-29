package models

import (
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/types"
)

// @ A private link to answer a form.
type FormLink struct {
	ID     uuid.UUID `json:"id"`
	FormID uuid.UUID `json:"form_id"`
	// @ Whose it is. Null for a link anybody who has it can use.
	Email *string `json:"email"`
	// @ Null when it never expires.
	ExpiresAt *time.Time `json:"expires_at"`
	CreatedBy uuid.UUID  `json:"created_by"`
	// @ If it was sent by email.
	Emailed   bool      `json:"emailed"`
	CreatedAt time.Time `json:"created_at"`
	// @ What proves it. Send it as `X-Form-Link` when answering in your own
	// @ design. Whoever has it can answer as that person.
	Token string `db:",optional" json:"token"`
	// @ The form's page, with the token in it.
	URL string `db:",optional" json:"url"`
}

// @ The body of createFormLinks.
type CreateFormLinksInput struct {
	// @ One link for each address. Left out, one link for anybody.
	Emails []types.Email `json:"emails" validate:"max=100" example:"[\"ana@example.com\"]"`
	// @ If each address gets its link by email.
	SendEmails bool `json:"send_emails"`
	// @ Left out, they never expire.
	ExpiresAt *time.Time `json:"expires_at"`
}

type FormLinkPage = Page[FormLink]

// FormLinkEmail is the job that sends a link.
type FormLinkEmail struct {
	LinkID uuid.UUID `json:"link_id"`
}
