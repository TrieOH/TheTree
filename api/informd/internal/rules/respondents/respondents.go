// Package respondents answers who is answering a form, and if they may. Unlike
// a form's own people, they don't need to be anyone.
package respondents

import (
	"context"
	"crypto/hmac"
	"errors"
	"net/http"
	"strings"
	"time"

	"lib/crypto"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/models"
	"uuid"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/httpserver"
)

// Operations are the public ones that look at who is calling.
var Operations = []string{"getAnswerableForm", "submitResponse", "checkAnswers", "uploadFile"}

type linkCtx struct{}

// Guard signs in whoever sent a valid token to a public route, and lets
// everyone else through as nobody. What needs a person says so itself.
func Guard(signIn func(http.Handler) http.Handler) httpserver.Guard {
	return httpserver.Guard{Name: "respondents", Only: Operations, With: func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "" {
				r = r.WithContext(signedIn(signIn, r))
			}
			if link := r.Header.Get("X-Form-Link"); link != "" {
				r = r.WithContext(context.WithValue(r.Context(), linkCtx{}, link))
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
	DB *db.DB
	// Secret goes into every person's code, so nobody can work out who is
	// behind one.
	Secret []byte
}

// Of is who is answering, nil when nobody knows. link is their private link,
// if they came with one that works.
func (s *Service) Of(ctx context.Context, formID uuid.UUID) (who *models.Respondent, link *models.FormLink, err error) {
	link, err = s.link(ctx, formID)
	if err != nil {
		return nil, nil, err
	}
	if link != nil && link.Email != nil {
		return &models.Respondent{Kind: models.RespondentInvited, ID: link.ID.String(), Email: link.Email}, link, nil
	}
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, link, nil //nolint:nilerr // nobody has to be signed in
	}
	who = &models.Respondent{Kind: models.RespondentAccount, ID: ident.Sub.ID.String()}
	if ident.Sub.VerifiedAt != nil {
		who.Email = ident.Sub.Email
	}
	return who, link, nil
}

// LinkToken is what proves a private link. It's made from its ID, so it isn't
// kept anywhere.
func (s *Service) LinkToken(linkID uuid.UUID) string {
	return linkID.String() + "." + crypto.HashHMACSHA256("form_link|"+linkID.String(), s.Secret)
}

// link is the private link in the request, nil without one. One that was
// deleted, expired or is another form's is refused, and not ignored: whoever
// has it should know.
func (s *Service) link(ctx context.Context, formID uuid.UUID) (*models.FormLink, error) {
	token, _ := ctx.Value(linkCtx{}).(string)
	if token == "" {
		return nil, nil //nolint:nilnil // most people have none
	}
	raw, _, _ := strings.Cut(token, ".")
	id, err := uuid.Parse(raw)
	if err != nil || !hmac.Equal([]byte(token), []byte(s.LinkToken(id))) {
		return nil, errs.ErrLinkDoesntWork
	}
	link, err := s.DB.GetFormLink(ctx, id)
	if errors.Is(err, errs.ErrFormLinkNotFound) {
		return nil, errs.ErrLinkDoesntWork
	}
	if err != nil {
		return nil, err
	}
	if link.FormID != formID || link.ExpiresAt != nil && link.ExpiresAt.Before(time.Now()) {
		return nil, errs.ErrLinkDoesntWork
	}
	return link, nil
}

// Answering is a form that someone is answering, the version they see and who
// they are. Whoever started before a new version finishes the one they saw.
func (s *Service) Answering(ctx context.Context, formID uuid.UUID, number *int) (*models.Form, *models.FormVersion, *models.Respondent, error) {
	form, err := s.DB.GetFormByID(ctx, formID)
	if err != nil {
		return nil, nil, nil, err
	}
	if form.Status != models.FormStatusOpen || form.Version == nil {
		return nil, nil, nil, errs.ErrFormNotOpen
	}
	who, err := s.Allowed(ctx, form)
	if err != nil {
		return nil, nil, nil, err
	}
	if number == nil {
		number = form.Version
	}
	version, err := s.DB.GetFormVersion(ctx, db.GetFormVersionParams{FormID: formID, Number: *number})
	return form, version, who, err
}

// Allowed is who is answering a form, if its audience has them.
func (s *Service) Allowed(ctx context.Context, form *models.Form) (*models.Respondent, error) {
	who, link, err := s.Of(ctx, form.ID)
	if err != nil {
		return nil, err
	}
	switch form.Settings.Audience {
	case models.AudienceSignedIn:
		if who == nil || who.Kind != models.RespondentAccount {
			return nil, errs.ErrSignInToAnswer
		}
	case models.AudienceInvited:
		if link == nil {
			return nil, errs.ErrLinkNeeded
		}
	case models.AudienceAnyone:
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
