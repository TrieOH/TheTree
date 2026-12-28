package responses

import (
	"context"
	"time"
	"uuid"

	"lib/crypto"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/rules/authz"
	"Informd/internal/rules/respondents"
	"Informd/models"

	"github.com/TrieOH/ts/kit/fielderr"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/validator"
)

type Deps struct {
	DB     *db.DB
	Authz  *authz.Service
	People *respondents.Service
}

type Operations struct {
	Deps

	limit *limit
}

func New(d Deps) *Operations { return &Operations{Deps: d, limit: newLimit()} }

// answering is a form that someone is answering, the version they see and who
// they are. Whoever started before a new version finishes the one they saw.
func (o *Operations) answering(ctx context.Context, formID uuid.UUID, number *int) (*models.Form, *models.FormVersion, *models.Respondent, error) {
	form, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return nil, nil, nil, err
	}
	if form.Status != models.FormStatusOpen || form.Version == nil {
		return nil, nil, nil, errs.ErrFormNotOpen
	}
	who, err := o.People.Allowed(ctx, form)
	if err != nil {
		return nil, nil, nil, err
	}
	if number == nil {
		number = form.Version
	}
	version, err := o.DB.GetFormVersion(ctx, db.GetFormVersionParams{FormID: formID, Number: *number})
	return form, version, who, err
}

// CheckAnswers says how someone is doing while they answer: what is wrong so
// far, what shows and which page comes next.
func (o *Operations) CheckAnswers(ctx context.Context, formID uuid.UUID, body models.CheckAnswersInput) (*models.AnswerCheck, error) {
	_, version, _, err := o.answering(ctx, formID, body.Version)
	if err != nil {
		return nil, err
	}
	return new(version.Definition.Check(body.Answers, body.PageID)), nil
}

func (o *Operations) SubmitResponse(ctx context.Context, formID uuid.UUID, body models.SubmitResponseInput) (*models.Response, error) {
	if !o.limit.take(ctx, formID) {
		return nil, httpserver.ErrRateLimited
	}
	form, version, who, err := o.answering(ctx, formID, body.Version)
	if err != nil {
		return nil, err
	}
	way, problems := version.Definition.CheckAnswers(body.Answers)
	if form.Settings.Anonymous && body.Email != nil {
		problems = append(problems, fielderr.Field{Field: "email", Message: "this form is anonymous, so it doesn't take an email"})
	}
	if len(problems) > 0 {
		return nil, &validator.Error{Fields: problems}
	}

	response := db.CreateResponseParams{
		ID: uuid.NewV7(), At: time.Now(), FormID: formID, Version: version.Number, Answers: way.Answers,
		Email: (*string)(body.Email), Respondent: who, Person: o.People.Person(formID, who), Once: form.Settings.Once,
	}
	if form.Settings.Anonymous {
		// Neither the ID nor the time may say who it was: both could be put
		// next to when someone was seen answering.
		response.ID, response.At, response.Respondent = uuid.New(), response.At.UTC().Truncate(24*time.Hour), nil
	}
	if body.IdempotencyKey != nil {
		// Kept as a code too: an app could have put someone's ID in it.
		response.IdempotencyKey = new(crypto.HashHMACSHA256(formID.String()+"|"+*body.IdempotencyKey, o.People.Secret))
		saved, err := o.repeated(ctx, &response)
		if err != nil || saved != nil {
			return saved, err
		}
	}
	created, err := o.DB.CreateResponse(ctx, response)
	if err != nil || created != nil {
		return created, err
	}
	return o.repeated(ctx, &response) // the same one arrived at the same moment
}

// repeated is the response that was already saved with the same key, or nil.
func (o *Operations) repeated(ctx context.Context, response *db.CreateResponseParams) (*models.Response, error) {
	saved, err := o.DB.GetResponseByKey(ctx, db.GetResponseByKeyParams{FormID: response.FormID, IdempotencyKey: response.IdempotencyKey})
	if err != nil || saved == nil {
		return nil, err
	}
	if !saved.Answers.Same(response.Answers) {
		return nil, errs.ErrIdempotencyKeyUsed
	}
	return saved, nil
}

func (o *Operations) ListResponses(ctx context.Context, formID uuid.UUID, cursor *uuid.UUID, limit *int) (*models.ResponsePage, error) {
	_, err := o.Authz.Form(ctx, formID, models.RoleMember)
	if err != nil {
		return nil, err
	}
	return models.NewPage(limit, func(r *models.Response) uuid.UUID { return r.ID }, func(limit int) ([]models.Response, error) {
		return o.DB.ListResponsesByForm(ctx, db.ListResponsesByFormParams{FormID: formID, Cursor: cursor, MaxRows: limit})
	})
}
