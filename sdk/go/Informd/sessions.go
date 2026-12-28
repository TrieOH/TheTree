package informd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
	"uuid"
)

// CreateFormSessionRequest can be empty, unless the form takes one response
// from each person: then it needs a User.
type CreateFormSessionRequest struct {
	// User is who is going to answer.
	User *AppUser `json:"user,omitempty"`
	// Answers are what your app knows already. Make each with Answer.
	Answers Answers `json:"answers,omitempty"`
	// Locked are the ones of those that the person can't change.
	Locked []uuid.UUID `json:"locked,omitempty"`
	// Hidden is by the hidden field's key.
	Hidden map[string]string `json:"hidden,omitempty"`
	// Tags are what the response is about, like an activity. When the form
	// takes one response from each person, it's one for each set of tags.
	Tags []TagRef `json:"tags,omitempty"`
	// ReturnURL is where Informd's page sends the person back to. It has to be
	// on one of the app key's sites.
	ReturnURL string `json:"return_url,omitempty"`
	// ExpiresAt is up to 30 days from now, and tomorrow when it's nil.
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// CreateFormSession lets one of your people answer a form. In your own design,
// give the Token to their browser, which sends it as X-Form-Session. For
// Informd's page, send them to the URL.
func (c *Client) CreateFormSession(ctx context.Context, formID uuid.UUID, req CreateFormSessionRequest) (*FormSession, error) {
	return into[FormSession](ctx, c, http.MethodPost, formPath(formID, "/sessions"), nil, req)
}

// GetFormSession says if a session was used, and which response it made. It's
// gone a day after it expires.
func (c *Client) GetFormSession(ctx context.Context, formID, sessionID uuid.UUID) (*FormSession, error) {
	return into[FormSession](ctx, c, http.MethodGet, formPath(formID, "/sessions/"+sessionID.String()), nil, nil)
}

// Answer writes a value as an answer: a text, a number, a bool, an option's ID,
// or a list of them.
func Answer(value any) json.RawMessage {
	raw, err := json.Marshal(value)
	if err != nil {
		panic(fmt.Sprintf("informd: %T can't be an answer: %v", value, err)) // a mistake in the code, and not in the data
	}
	return raw
}
