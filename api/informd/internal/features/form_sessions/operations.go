// Package form_sessions is how an app lets its own people answer a form inside
// of it: its server says who they are and what it knows already.
package form_sessions

import (
	"context"
	"slices"
	"strings"
	"time"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/rules/authz"
	"Informd/internal/rules/respondents"
	"Informd/models"

	"github.com/TrieOH/ts/kit/fielderr"
	"github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/validator"
)

const (
	lifetime    = 24 * time.Hour
	maxLifetime = 30 * 24 * time.Hour
)

type Deps struct {
	DB     *db.DB
	Authz  *authz.Service
	People *respondents.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.Daily("form_sessions.cleanup", o.DeleteOld)}
}

func (o *Operations) DeleteOld(ctx context.Context) error { return o.DB.DeleteOldFormSessions(ctx) }

func (o *Operations) shown(session *models.FormSession) *models.FormSession {
	session.Token = o.People.SessionToken(session.ID)
	session.URL = o.People.AppURL + "/f/" + session.FormID.String() + "?session=" + session.Token
	return session
}

// CreateFormSession starts one for a form that can be answered now, so the app
// hears of a problem before its people do.
func (o *Operations) CreateFormSession(ctx context.Context, formID uuid.UUID, body models.CreateFormSessionInput) (*models.FormSession, error) {
	caller, err := o.Authz.Form(ctx, formID, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	form, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return nil, err
	}
	err = respondents.OnTime(form)
	if err != nil {
		return nil, err
	}
	switch {
	case form.Settings.Audience == models.AudienceSignedIn || form.Settings.Audience == models.AudienceInvited:
		return nil, errs.ErrNotForApps
	case form.Settings.Once && body.User == nil:
		return nil, errs.ErrSessionNeedsUser
	}
	version, err := o.DB.GetFormVersion(ctx, db.GetFormVersionParams{FormID: formID, Number: *form.Version})
	if err != nil {
		return nil, err
	}
	id := uuid.New()
	session, err := prepared(&version.Definition, &body, id, caller.Key)
	if err != nil {
		return nil, err
	}
	session.ID, session.FormID, session.Version, session.KeyID = id, formID, version.Number, caller.ID
	created, err := o.DB.CreateFormSession(ctx, session)
	if err != nil {
		return nil, err
	}
	return o.shown(created), nil
}

// prepared checks what the app sent against the version its person will see.
func prepared(asked *models.Definition, body *models.CreateFormSessionInput, id uuid.UUID, key *models.AppKey) (db.CreateFormSessionParams, error) {
	answers, problems := asked.CheckGiven(body.Answers)
	for _, id := range body.Unknown() {
		problems = append(problems, fielderr.Field{Field: "locked", Message: "answer " + id.String() + " too, or nobody could"})
	}
	for key := range body.Hidden {
		if !slices.ContainsFunc(asked.Hidden, func(field models.HiddenField) bool { return field.Key == key }) {
			problems = append(problems, fielderr.Field{Field: "hidden." + key, Message: "this form has no such hidden field"})
		}
	}
	now := time.Now()
	expiresAt := now.Add(lifetime)
	if body.ExpiresAt != nil {
		expiresAt = *body.ExpiresAt
	}
	if !expiresAt.After(now) || expiresAt.After(now.Add(maxLifetime)) {
		problems = append(problems, fielderr.Field{Field: "expires_at", Message: "it has to be in the next 30 days"})
	}
	if body.User != nil && strings.TrimSpace(body.User.ID) != body.User.ID {
		problems = append(problems, fielderr.Field{Field: "user.id", Message: "it can't start or end with a space"})
	}
	var returnURL *string
	if body.ReturnURL != nil {
		returnURL = models.ReturnURL(string(*body.ReturnURL), key.Sites, id)
		if returnURL == nil {
			problems = append(problems, fielderr.Field{Field: "return_url", Message: "it isn't on one of the app key's sites; add its website there first"})
		}
	}
	if len(problems) > 0 {
		return db.CreateFormSessionParams{}, &validator.Error{Fields: problems}
	}
	return db.CreateFormSessionParams{
		AppUser: body.User, Answers: answers, Locked: append([]uuid.UUID{}, body.Locked...), Hidden: asked.HiddenValues(body.Hidden),
		Tags: append([]models.TagRef{}, body.Tags...), ReturnUrl: returnURL, ExpiresAt: expiresAt,
	}, nil
}

func (o *Operations) GetFormSession(ctx context.Context, formID, sessionID uuid.UUID) (*models.FormSession, error) {
	_, err := o.Authz.Form(ctx, formID, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	session, err := o.DB.GetFormSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if session.FormID != formID {
		return nil, errs.ErrFormSessionNotFound
	}
	return o.shown(session), nil
}
