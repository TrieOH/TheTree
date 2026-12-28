package models

import (
	"maps"
	"slices"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/types"
)

// @ One person of an app, answering one form. The app's server starts it, and
// @ gives its token to whoever answers. It's good for one response.
type FormSession struct {
	ID     uuid.UUID `json:"id"`
	FormID uuid.UUID `json:"form_id"`
	// @ The version it was made for, which is the one they see.
	Version int       `json:"version"`
	KeyID   uuid.UUID `json:"key_id"`
	// @ Null when the app didn't say who it is.
	User *AppUser `db:"app_user" json:"user"`
	// @ What is answered to begin with, by the question's ID.
	Answers Answers `json:"answers"`
	// @ The questions whose answer can't be changed.
	Locked []uuid.UUID `json:"locked"`
	// @ By the hidden field's key.
	Hidden map[string]string `json:"hidden"`
	// @ The tags the response gets.
	Tags      []TagRef  `json:"tags"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
	// @ When the form was sent. Null if it wasn't yet, and only the day for an
	// @ anonymous form.
	UsedAt *time.Time `json:"used_at"`
	// @ The response it made. Always null for an anonymous form.
	ResponseID *uuid.UUID `json:"response_id"`
	// @ What proves it. Send it as `X-Form-Session` when answering. Whoever has
	// @ it can answer as that person.
	Token string `db:",optional" json:"token"`
	// @ Informd's page for it, with the token in it. Send the person there, or
	// @ use the token in your own design.
	URL string `db:",optional" json:"url"`
	// @ Where that page sends them back to.
	ReturnURL *string `json:"return_url"`
}

// @ Someone who uses an app, as the app knows them. Informd takes its word.
type AppUser struct {
	// @ Your app's own ID for them. "Once per person" goes by it, so it can't
	// @ change.
	ID    string       `json:"id"    validate:"required,max=200"  example:"user-42"`
	Email *types.Email `json:"email" example:"ana@example.com"`
	Name  *string      `json:"name"  validate:"omitempty,max=255" example:"Ana Souza"`
}

// @ The body of createFormSession.
type CreateFormSessionInput struct {
	// @ Who is going to answer. Needed when the form takes one response from
	// @ each person.
	User *AppUser `json:"user"`
	// @ What your app knows already, by the question's ID.
	Answers Answers `json:"answers"`
	// @ The ones of those that the person can't change.
	Locked []uuid.UUID `json:"locked" validate:"max=200"`
	// @ By the hidden field's key.
	Hidden map[string]string `json:"hidden"`
	// @ What the response is about, like an activity. When the form takes one
	// @ response from each person, it's one for each set of tags.
	Tags []TagRef `json:"tags" validate:"max=20,dive"`
	// @ Where Informd's page sends the person back to, sent or not. It has to be
	// @ on one of your app key's `sites`. `form_session` is added to it, with
	// @ this session's ID: get the session to see if it was used.
	ReturnURL *types.URL `json:"return_url" validate:"omitempty,max=2000" example:"https://example.com/events/34"`
	// @ Up to 30 days from now, and tomorrow if left out.
	ExpiresAt *time.Time `json:"expires_at"`
}

// @ What the app prepared, for whoever is answering.
type PreparedAnswers struct {
	// @ What is answered to begin with, by the question's ID.
	Answers Answers `json:"answers"`
	// @ The questions to show as they are: changing them does nothing.
	Locked    []uuid.UUID `json:"locked"`
	ExpiresAt time.Time   `json:"expires_at"`
	// @ Where to send them after, or if they give up.
	ReturnURL *string `json:"return_url"`
}

// Respondent is who the app says is answering, nil when it didn't.
func (s *FormSession) Respondent() *Respondent {
	if s.User == nil {
		return nil
	}
	return &Respondent{Kind: RespondentAppUser, ID: s.User.ID, Email: (*string)(s.User.Email), Name: s.User.Name}
}

// Fill puts the app's locked answers over what someone sent. Questions this
// version doesn't have are left out.
func (s *FormSession) Fill(asked *Definition, answers Answers) Answers {
	if s == nil || len(s.Locked) == 0 {
		return answers
	}
	out := maps.Clone(answers)
	if out == nil {
		out = Answers{}
	}
	questions := asked.Questions()
	for _, id := range s.Locked {
		if questions[id] != nil {
			out[id] = s.Answers[id]
		}
	}
	return out
}

// FillHidden is Fill for the hidden fields. All of the app's are locked.
func (s *FormSession) FillHidden(sent map[string]string) map[string]string {
	if s == nil {
		return sent
	}
	out := maps.Clone(sent)
	if out == nil {
		out = map[string]string{}
	}
	maps.Copy(out, s.Hidden)
	return out
}

// Unknown are the locked questions the app didn't answer.
func (in *CreateFormSessionInput) Unknown() []uuid.UUID {
	return slices.DeleteFunc(slices.Clone(in.Locked), func(id uuid.UUID) bool { return in.Answers[id] != nil })
}
