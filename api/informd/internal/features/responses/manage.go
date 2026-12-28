package responses

import (
	"context"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/features/audit_log"
	"Informd/internal/features/tags"
	"Informd/models"

	"github.com/TrieOH/ts/kit/fielderr"
	"github.com/TrieOH/ts/kit/validator"
)

// received are responses with what only the form's people see.
func (o *Operations) received(ctx context.Context, responses ...models.Response) ([]models.ReceivedResponse, error) {
	ids := make([]uuid.UUID, len(responses))
	for i := range responses {
		ids[i] = responses[i].ID
	}
	of, err := tags.OfResponses(ctx, o.DB, ids...)
	if err != nil {
		return nil, err
	}
	out := make([]models.ReceivedResponse, len(responses))
	for i := range responses {
		out[i] = models.ReceivedResponse{Response: responses[i], Tags: of[responses[i].ID]}
	}
	return out, nil
}

// response is one of a form's, for whoever has a role there.
func (o *Operations) response(ctx context.Context, formID, responseID uuid.UUID, minRole models.Role) (*models.Response, error) {
	_, err := o.Authz.Form(ctx, formID, minRole)
	if err != nil {
		return nil, err
	}
	response, err := o.DB.GetResponse(ctx, responseID)
	if err != nil {
		return nil, err
	}
	if response.FormID != formID {
		return nil, errs.ErrResponseNotFound
	}
	return response, nil
}

func (o *Operations) ListResponses(ctx context.Context, formID uuid.UUID, f models.ResponseFilter) (*models.ResponsePage, error) {
	_, err := o.Authz.Form(ctx, formID, models.RoleMember)
	if err != nil {
		return nil, err
	}
	page, err := models.NewPage(f.Limit, func(r *models.Response) uuid.UUID { return r.ID }, func(limit int) ([]models.Response, error) {
		return o.Find(ctx, formID, f, limit)
	})
	if err != nil {
		return nil, err
	}
	received, err := o.received(ctx, page.Items...)
	return &models.ResponsePage{Items: received, NextCursor: page.NextCursor}, err
}

// Find are the newest responses that match, up to limit.
func (o *Operations) Find(ctx context.Context, formID uuid.UUID, f models.ResponseFilter, limit int) ([]models.Response, error) {
	if f.Answer != nil && f.QuestionID == nil {
		return nil, &validator.Error{Fields: []fielderr.Field{{Field: "question_id", Message: "say which question has this answer"}}}
	}
	var question *string
	if f.QuestionID != nil {
		question = new(f.QuestionID.String())
	}
	return o.DB.ListResponsesByForm(ctx, db.ListResponsesByFormParams{
		FormID: formID, TagID: f.TagID, ExternalTagID: f.ExternalTagID, Since: f.Since, Until: f.Until, RespondentID: f.RespondentID, Email: f.Email,
		QuestionID: question, Answer: f.Answer, Cursor: f.Cursor, MaxRows: limit,
	})
}

func (o *Operations) GetResponse(ctx context.Context, formID, responseID uuid.UUID) (*models.ResponseInFull, error) {
	response, err := o.response(ctx, formID, responseID, models.RoleMember)
	if err != nil {
		return nil, err
	}
	received, err := o.received(ctx, *response)
	if err != nil {
		return nil, err
	}
	version, err := o.DB.GetFormVersion(ctx, db.GetFormVersionParams{FormID: formID, Number: response.Version})
	if err != nil {
		return nil, err
	}
	files, err := o.DB.ListFilesOfResponses(ctx, []uuid.UUID{responseID})
	if err != nil {
		return nil, err
	}
	full := &models.ResponseInFull{ReceivedResponse: received[0], Asked: version.Definition, Files: files}
	return full, o.Files.Show(ctx, &full.Asked)
}

func (o *Operations) SetResponseTags(ctx context.Context, formID, responseID uuid.UUID, body models.SetResponseTagsInput) (*models.ReceivedResponse, error) {
	response, err := o.response(ctx, formID, responseID, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	form, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return nil, err
	}
	received := &models.ReceivedResponse{Response: *response}
	err = o.DB.WithTx(ctx, func(ctx context.Context) error {
		received.Tags, err = tags.PutOnResponse(ctx, o.DB, form, responseID, body.Tags)
		return err
	})
	event := audit_log.Event{Action: models.AuditResponseTagged, FormID: &formID, Target: &responseID}
	if err != nil {
		o.Audit.FailedIf(ctx, err, event)
		return nil, err
	}
	o.Audit.Observe(ctx, event)
	return received, nil
}
