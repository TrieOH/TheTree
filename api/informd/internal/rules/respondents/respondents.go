// Package respondents answers who is answering a form, and if they may. Unlike
// a form's own people, they don't need to be anyone.
package respondents

import (
	"context"
	"crypto/hmac"
	"errors"
	"net/http"
	"slices"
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
var Operations = []string{"getAnswerableForm", "submitResponse", "checkAnswers", "uploadFile", "getUnfinished", "saveUnfinished", "deleteUnfinished", "getMyResponse", "editMyResponse"}

type (
	linkCtx       struct{}
	unfinishedCtx struct{}
	responseCtx   struct{}
	sessionCtx    struct{}
	siteCtx       struct{}
)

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
			if token := r.Header.Get("X-Unfinished-Token"); token != "" {
				r = r.WithContext(context.WithValue(r.Context(), unfinishedCtx{}, token))
			}
			if token := r.Header.Get("X-Response-Token"); token != "" {
				r = r.WithContext(context.WithValue(r.Context(), responseCtx{}, token))
			}
			if token := r.Header.Get("X-Form-Session"); token != "" {
				r = r.WithContext(context.WithValue(r.Context(), sessionCtx{}, token))
				r = r.WithContext(context.WithValue(r.Context(), siteCtx{}, r.Header.Get("Origin")))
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
	// AppURL is Informd's own website.
	AppURL string
}

// Answerer is whoever is answering a form.
type Answerer struct {
	// Who is nil when nobody knows.
	Who *models.Respondent
	// Person is their code in this form, nil when nobody knows who they are.
	Person *string
	// Topic is what their app says it's about: "once" is once for each.
	Topic string
	// Link is their private link and Session the one their app started, if they
	// came with one that works.
	Link    *models.FormLink
	Session *models.FormSession
}

// Code is what stands for someone in one form.
func (s *Service) Code(formID uuid.UUID, who *models.Respondent) string {
	return crypto.HashHMACSHA256(who.Key(formID), s.Secret)
}

func (s *Service) answerer(formID uuid.UUID, a Answerer) *Answerer {
	if a.Who != nil {
		a.Person = new(s.Code(formID, a.Who))
	}
	return &a
}

// Of is who is answering. An app's session comes first: it says who it's for.
func (s *Service) Of(ctx context.Context, formID uuid.UUID) (*Answerer, error) {
	session, err := s.session(ctx, formID)
	if err != nil {
		return nil, err
	}
	if session != nil {
		return s.answerer(formID, Answerer{Who: session.Respondent(), Topic: s.topic(session.Tags), Session: session}), nil
	}
	link, err := s.link(ctx, formID)
	if err != nil {
		return nil, err
	}
	if link != nil && link.Email != nil {
		return s.answerer(formID, Answerer{Who: &models.Respondent{Kind: models.RespondentInvited, ID: link.ID.String(), Email: link.Email}, Link: link}), nil
	}
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return &Answerer{Link: link}, nil //nolint:nilerr // nobody has to be signed in
	}
	who := &models.Respondent{Kind: models.RespondentAccount, ID: ident.Sub.ID.String()}
	if ident.Sub.VerifiedAt != nil {
		who.Email = ident.Sub.Email
	}
	return s.answerer(formID, Answerer{Who: who, Link: link}), nil
}

// topic is a code for a set of tags, the same in any order. It goes by what
// the app calls them, so it stays when the form moves.
func (s *Service) topic(tags []models.TagRef) string {
	if len(tags) == 0 {
		return ""
	}
	names := make([]string, len(tags))
	for i, tag := range tags {
		names[i] = "name:" + tag.Name
		if tag.ExternalID != nil {
			names[i] = "id:" + *tag.ExternalID
		}
	}
	slices.Sort(names)
	return crypto.HashHMACSHA256("topic|"+strings.Join(slices.Compact(names), "\n"), s.Secret)
}

// token proves an ID was given by Informd. It's made from the ID, so it isn't
// kept anywhere. Each kind of thing has its own.
func (s *Service) token(kind string, id uuid.UUID) string {
	return id.String() + "." + crypto.HashHMACSHA256(kind+"|"+id.String(), s.Secret)
}

// proven is the ID in a token, nil when Informd didn't make it.
func (s *Service) proven(kind, token string) *uuid.UUID {
	raw, _, _ := strings.Cut(token, ".")
	id, err := uuid.Parse(raw)
	if err != nil || !hmac.Equal([]byte(token), []byte(s.token(kind, id))) {
		return nil
	}
	return &id
}

// LinkToken is what proves a private link.
func (s *Service) LinkToken(linkID uuid.UUID) string { return s.token("form_link", linkID) }

// UnfinishedToken is what finds saved answers again.
func (s *Service) UnfinishedToken(id uuid.UUID) string { return s.token("unfinished", id) }

// ResponseToken is what lets whoever sent a response change it.
func (s *Service) ResponseToken(id uuid.UUID) string { return s.token("response", id) }

// SessionToken is what lets an app's person answer.
func (s *Service) SessionToken(id uuid.UUID) string { return s.token("form_session", id) }

func (s *Service) sessionID(ctx context.Context) (id *uuid.UUID, sent bool) {
	token, _ := ctx.Value(sessionCtx{}).(string)
	return s.proven("form_session", token), token != ""
}

// session is the app's session in the request, nil without one. Like a link,
// one that doesn't work is refused.
func (s *Service) session(ctx context.Context, formID uuid.UUID) (*models.FormSession, error) {
	id, sent := s.sessionID(ctx)
	if !sent {
		return nil, nil //nolint:nilnil // most people have none
	}
	if id == nil {
		return nil, errs.ErrSessionDoesntWork
	}
	session, err := s.DB.GetFormSession(ctx, *id)
	if errors.Is(err, errs.ErrFormSessionNotFound) {
		return nil, errs.ErrSessionDoesntWork
	}
	if err != nil {
		return nil, err
	}
	if session.FormID != formID || session.ExpiresAt.Before(time.Now()) {
		return nil, errs.ErrSessionDoesntWork
	}
	return session, s.onItsSite(ctx, session)
}

// onItsSite refuses a session on a website its app doesn't have. Only a
// browser says where it is: anything else could say what it wants, and needs
// the token all the same.
func (s *Service) onItsSite(ctx context.Context, session *models.FormSession) error {
	site, _ := ctx.Value(siteCtx{}).(string)
	if site == "" || site == s.AppURL {
		return nil
	}
	key, err := s.DB.GetAppKey(ctx, session.KeyID) // also a revoked one: what it started goes on
	if err != nil {
		return err
	}
	if len(key.Sites) > 0 && !slices.Contains(key.Sites, strings.ToLower(site)) {
		return errs.ErrSiteNotApproved
	}
	return nil
}

// Take counts one more call for a form in a limit. Whoever comes with an app's
// session isn't counted by their address: the app's server may be the one
// calling, for all of its people.
func (s *Service) Take(ctx context.Context, limit *Limit, formID uuid.UUID) bool {
	id, _ := s.sessionID(ctx)
	return limit.take(ctx, formID, id == nil)
}

// Response is the ID of the response in the request, nil without one.
func (s *Service) Response(ctx context.Context) *uuid.UUID {
	token, _ := ctx.Value(responseCtx{}).(string)
	return s.proven("response", token)
}

// Unfinished is the ID of the saved answers in the request, nil without them.
func (s *Service) Unfinished(ctx context.Context) *uuid.UUID {
	token, _ := ctx.Value(unfinishedCtx{}).(string)
	return s.proven("unfinished", token)
}

// link is the private link in the request, nil without one. One that was
// deleted, expired or is another form's is refused, and not ignored: whoever
// has it should know.
func (s *Service) link(ctx context.Context, formID uuid.UUID) (*models.FormLink, error) {
	token, _ := ctx.Value(linkCtx{}).(string)
	if token == "" {
		return nil, nil //nolint:nilnil // most people have none
	}
	id := s.proven("form_link", token)
	if id == nil {
		return nil, errs.ErrLinkDoesntWork
	}
	link, err := s.DB.GetFormLink(ctx, *id)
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

// OnTime says if a form takes answers now.
func OnTime(form *models.Form) error {
	now := time.Now()
	switch {
	case form.DeletedAt != nil:
		return errs.ErrFormNotFound
	case form.BlockedAt != nil:
		return errs.ErrFormBlocked
	case form.Status != models.FormStatusOpen || form.Version == nil:
		return errs.ErrFormNotOpen
	case form.Settings.OpensAt != nil && now.Before(*form.Settings.OpensAt):
		return &errs.OpensLaterError{OpensAt: form.Settings.OpensAt.UTC().Format(time.RFC3339)}
	case form.Settings.ClosesAt != nil && !now.Before(*form.Settings.ClosesAt):
		return errs.ErrFormNotOpen
	}
	return nil
}

// Full says if a form took all the responses it takes.
func (s *Service) Full(ctx context.Context, form *models.Form) (bool, error) {
	if form.Settings.MaxResponses == nil {
		return false, nil
	}
	count, err := s.DB.CountFormResponses(ctx, form.ID)
	return count >= int64(*form.Settings.MaxResponses), err
}

// Answering is a form that someone is answering, the version they see and who
// they are. Whoever started before a new version finishes the one they saw.
func (s *Service) Answering(ctx context.Context, formID uuid.UUID, number *int) (*models.Form, *models.FormVersion, *Answerer, error) {
	form, err := s.DB.GetFormByID(ctx, formID)
	if err != nil {
		return nil, nil, nil, err
	}
	err = OnTime(form)
	if err != nil {
		return nil, nil, nil, err
	}
	who, err := s.Allowed(ctx, form)
	if err != nil {
		return nil, nil, nil, err
	}
	if number == nil {
		number = who.Version(form)
	}
	version, err := s.DB.GetFormVersion(ctx, db.GetFormVersionParams{FormID: formID, Number: *number})
	return form, version, who, err
}

// Version is the one to show whoever is answering: a session keeps the one it
// was made for.
func (a *Answerer) Version(form *models.Form) *int {
	if a.Session != nil {
		return &a.Session.Version
	}
	return form.Version
}

// Allowed is who is answering a form, if its audience has them.
func (s *Service) Allowed(ctx context.Context, form *models.Form) (*Answerer, error) {
	a, err := s.Of(ctx, form.ID)
	if err != nil {
		return nil, err
	}
	switch form.Settings.Audience {
	case models.AudienceSignedIn:
		if a.Who == nil || a.Who.Kind != models.RespondentAccount {
			return nil, errs.ErrSignInToAnswer
		}
	case models.AudienceInvited:
		if a.Link == nil {
			return nil, errs.ErrLinkNeeded
		}
	case models.AudienceApp:
		if a.Session == nil {
			return nil, errs.ErrAppNeeded
		}
		if form.Settings.Once && a.Person == nil {
			return nil, errs.ErrSessionNeedsUser
		}
	case models.AudienceAnyone:
	}
	return a, nil
}
