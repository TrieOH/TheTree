package models

import (
	"time"

	"github.com/TrieOH/ts/kit/fielderr"
	"github.com/TrieOH/ts/kit/types"
)

// @ How a form is answered. It isn't part of a version: a change counts at
// @ once.
type FormSettings struct {
	// @ Who may answer. `anyone` proves nothing about who they are.
	// @ `signed_in` needs an Informd account, and `invited` one of the form's
	// @ private links. With `app`, only an app with an app key can let people
	// @ answer, with a form session for each.
	Audience Audience `json:"audience" validate:"required,oneof=anyone signed_in invited app" example:"anyone"`
	// @ If each person answers only once. Not for `anyone`, because nothing
	// @ tells them apart. A link that isn't for one person can be used by many.
	Once bool `json:"once"`
	// @ If nobody is told who answered. It can't change once there are
	// @ responses.
	Anonymous bool `json:"anonymous"`
	// @ If people can change their answers after sending them, while the form
	// @ is open.
	Editable bool `json:"editable"`
	// @ When an open form starts taking answers. Null for at once.
	OpensAt *time.Time `json:"opens_at"`
	// @ When it stops. Null for never.
	ClosesAt *time.Time `json:"closes_at"`
	// @ How many responses it takes. Null for any number.
	MaxResponses *int `json:"max_responses" validate:"omitempty,min=1" example:"200"`
	// @ What people read after sending. Null for the usual message.
	ThanksMessage *string `json:"thanks_message" validate:"omitempty,max=2000" example:"See you at the event!"`
	// @ Where they can go next.
	ThanksURL *types.URL `json:"thanks_url" example:"https://example.com"`
	// @ If whoever answers gets a copy by email. Only to an address that is
	// @ proven to be theirs: their account's, or the one of their private
	// @ link.
	EmailCopy bool `json:"email_copy"`
}

type Audience string

const (
	AudienceAnyone   Audience = "anyone"
	AudienceSignedIn Audience = "signed_in"
	AudienceInvited  Audience = "invited"
	AudienceApp      Audience = "app"
)

// Problems are what doesn't go together in the settings.
func (s *FormSettings) Problems() []fielderr.Field {
	var out []fielderr.Field
	if s.Once && s.Audience == AudienceAnyone {
		out = append(out, fielderr.Field{Field: "once", Message: "nothing tells people apart when anyone may answer; choose another audience"})
	}
	if s.OpensAt != nil && s.ClosesAt != nil && !s.ClosesAt.After(*s.OpensAt) {
		out = append(out, fielderr.Field{Field: "closes_at", Message: "it has to be after opens_at"})
	}
	return out
}

// identifying are the questions that say who someone is.
var identifying = map[QuestionType]bool{QuestionEmail: true, QuestionCPF: true, QuestionPhone: true}

// Reveals are the questions that don't belong in an anonymous form.
func (d *Definition) Reveals() []fielderr.Field {
	var out []fielderr.Field
	d.each(func(at string, q *Question) {
		if identifying[q.Type] {
			out = append(out, fielderr.Field{Field: at + ".type", Message: "an anonymous form can't ask for an email, a CPF or a phone number"})
		}
	})
	if len(d.Hidden) > 0 {
		out = append(out, fielderr.Field{Field: "hidden", Message: "an anonymous form has no hidden fields: a link could say who opened it"})
	}
	return out
}
