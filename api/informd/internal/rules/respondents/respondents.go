// Package respondents answers who is answering a form, and if they may. Unlike
// a form's own people, they don't need to be anyone.
package respondents

import (
	"context"
	"net/http"
	"time"

	"lib/crypto"

	"Informd/gen/errs"
	"Informd/models"
	"uuid"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/httpserver"
)

// Operations are the public ones that look at who is calling.
var Operations = []string{"getAnswerableForm", "submitResponse", "checkAnswers"}

// Guard signs in whoever sent a valid token to a public route, and lets
// everyone else through as nobody. What needs a person says so itself.
func Guard(signIn func(http.Handler) http.Handler) httpserver.Guard {
	return httpserver.Guard{Name: "respondents", Only: Operations, With: func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "" {
				r = r.WithContext(signedIn(signIn, r))
			}
			next.ServeHTTP(w, r)
		})
	}}
}

// signedIn is the request's context with whoever its token names, or as it was
// when the token is no good. The check runs in a context of its own, because
// the operation doesn't list what a bad token would answer.
func signedIn(signIn func(http.Handler) http.Handler, r *http.Request) context.Context {
	alone, cancel := context.WithTimeout(context.Background(), signInTimeout)
	defer cancel()
	var ident *idx.Identity
	signIn(http.HandlerFunc(func(_ http.ResponseWriter, signed *http.Request) {
		ident, _ = idx.RequireIdentity(signed.Context())
	})).ServeHTTP(discard{}, r.WithContext(alone))
	if ident == nil {
		return r.Context()
	}
	return idx.WithIdentity(r.Context(), ident)
}

const signInTimeout = 5 * time.Second

// discard is where the refusal of a bad token goes.
type discard struct{}

func (discard) Header() http.Header         { return http.Header{} }
func (discard) Write(b []byte) (int, error) { return len(b), nil }
func (discard) WriteHeader(int)             {}

// Service knows the people who answer.
type Service struct {
	// Secret goes into every person's code, so nobody can work out who is
	// behind one.
	Secret []byte
}

// Of is who is answering, nil when nobody knows.
func (*Service) Of(ctx context.Context) *models.Respondent {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil
	}
	who := &models.Respondent{Kind: models.RespondentAccount, ID: ident.Sub.ID.String()}
	if ident.Sub.VerifiedAt != nil {
		who.Email = ident.Sub.Email
	}
	return who
}

// Allowed is who is answering a form, if its audience has them.
func (s *Service) Allowed(ctx context.Context, form *models.Form) (*models.Respondent, error) {
	who := s.Of(ctx)
	if form.Settings.Audience == models.AudienceSignedIn && (who == nil || who.Kind != models.RespondentAccount) {
		return nil, errs.ErrSignInToAnswer
	}
	return who, nil
}

// Person is someone's code in a form, nil when nobody knows who they are.
func (s *Service) Person(formID uuid.UUID, who *models.Respondent) *string {
	if who == nil {
		return nil
	}
	return new(crypto.HashHMACSHA256(who.Key(formID), s.Secret))
}
