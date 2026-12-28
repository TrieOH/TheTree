package responses

import (
	"context"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/rules/authz"
	"Informd/models"

	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/validator"
)

type Deps struct {
	DB    *db.DB
	Authz *authz.Service
}

type Operations struct {
	Deps

	limit *limit
}

func New(d Deps) *Operations { return &Operations{Deps: d, limit: newLimit()} }

// answering is the version of a form that someone is answering, as long as
// it's open. Whoever started before a new version finishes the one they saw.
func (o *Operations) answering(ctx context.Context, formID uuid.UUID, number *int) (*models.FormVersion, error) {
	form, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return nil, err
	}
	if form.Status != models.FormStatusOpen || form.Version == nil {
		return nil, errs.ErrFormNotOpen
	}
	if number == nil {
		number = form.Version
	}
	return o.DB.GetFormVersion(ctx, db.GetFormVersionParams{FormID: formID, Number: *number})
}

// CheckAnswers says how someone is doing while they answer: what is wrong so
// far, what shows and which page comes next.
func (o *Operations) CheckAnswers(ctx context.Context, formID uuid.UUID, body models.CheckAnswersInput) (*models.AnswerCheck, error) {
	version, err := o.answering(ctx, formID, body.Version)
	if err != nil {
		return nil, err
	}
	return new(version.Definition.Check(body.Answers, body.PageID)), nil
}

func (o *Operations) SubmitResponse(ctx context.Context, formID uuid.UUID, body models.SubmitResponseInput) (*models.Response, error) {
	if !o.limit.take(ctx, formID) {
		return nil, httpserver.ErrRateLimited
	}
	version, err := o.answering(ctx, formID, body.Version)
	if err != nil {
		return nil, err
	}
	way, problems := version.Definition.CheckAnswers(body.Answers)
	if len(problems) > 0 {
		return nil, &validator.Error{Fields: problems}
	}
	response, err := o.DB.CreateResponse(ctx, db.CreateResponseParams{
		FormID: formID, Version: version.Number, Email: (*string)(body.Email), Answers: way.Answers, IdempotencyKey: body.IdempotencyKey,
	})
	if err != nil || response != nil {
		return response, err
	}
	saved, err := o.DB.GetResponseByKey(ctx, db.GetResponseByKeyParams{FormID: formID, IdempotencyKey: body.IdempotencyKey})
	if err != nil {
		return nil, err
	}
	if !saved.Answers.Same(way.Answers) {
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
