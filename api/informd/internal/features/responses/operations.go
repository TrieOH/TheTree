package responses

import (
	"context"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/rules/authz"
	"Informd/models"
)

type Deps struct {
	DB    *db.DB
	Authz *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) SubmitResponse(ctx context.Context, formID uuid.UUID, body models.SubmitResponseInput) (*models.Response, error) {
	form, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return nil, err
	}
	if form.Status != models.FormStatusOpen || form.Version == nil {
		return nil, errs.ErrFormNotOpen
	}
	// Whoever opened the form before a new version finishes the one they saw.
	number := *form.Version
	if body.Version != nil {
		number = *body.Version
	}
	version, err := o.DB.GetFormVersion(ctx, db.GetFormVersionParams{FormID: formID, Number: number})
	if err != nil {
		return nil, err
	}
	return o.DB.CreateResponse(ctx, db.CreateResponseParams{FormID: formID, Version: version.Number, Email: (*string)(body.Email), Answers: body.Answers})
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
