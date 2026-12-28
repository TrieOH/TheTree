package responses

import (
	"context"
	"time"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/models"

	"github.com/TrieOH/ts/kit/validator"
)

// mine is the response of whoever is asking, and the version they answered.
func (o *Operations) mine(ctx context.Context, formID uuid.UUID) (*models.Form, *models.Response, *models.FormVersion, error) {
	form, _, who, err := o.People.Answering(ctx, formID, nil)
	if err != nil {
		return nil, nil, nil, err
	}
	id, person := o.People.Response(ctx), o.People.Person(formID, who)
	if id == nil && person == nil {
		return nil, nil, nil, errs.ErrResponseNotFound
	}
	response, err := o.DB.GetMyResponse(ctx, db.GetMyResponseParams{FormID: formID, ID: id, Person: person})
	if err != nil {
		return nil, nil, nil, err
	}
	version, err := o.DB.GetFormVersion(ctx, db.GetFormVersionParams{FormID: formID, Number: response.Version})
	return form, response, version, err
}

func (o *Operations) GetMyResponse(ctx context.Context, formID uuid.UUID) (*models.MyResponse, error) {
	_, response, version, err := o.mine(ctx, formID)
	if err != nil {
		return nil, err
	}
	mine := &models.MyResponse{SentResponse: *o.sent(response), Definition: version.Definition}
	return mine, o.Files.Show(ctx, &mine.Definition)
}

func (o *Operations) EditMyResponse(ctx context.Context, formID uuid.UUID, body models.EditMyResponseInput) (*models.SentResponse, error) {
	form, response, version, err := o.mine(ctx, formID)
	if err != nil {
		return nil, err
	}
	if !form.Settings.Editable {
		return nil, errs.ErrNotEditable
	}
	way, problems := version.Definition.CheckAnswers(body.Answers)
	if len(problems) > 0 {
		return nil, &validator.Error{Fields: problems}
	}
	at := time.Now()
	if form.Settings.Anonymous {
		at = at.UTC().Truncate(24 * time.Hour)
	}
	edited, err := o.replace(ctx, response, way, &at)
	return o.sent(edited), err
}

// replace gives a response other answers, with their files.
func (o *Operations) replace(ctx context.Context, response *models.Response, way models.Way, editedAt *time.Time) (*models.Response, error) {
	files, problems, err := o.Files.Sent(ctx, response.FormID, &response.ID, way)
	if err != nil {
		return nil, err
	}
	if len(problems) > 0 {
		return nil, &validator.Error{Fields: problems}
	}
	if files == nil {
		files = []uuid.UUID{} // or the database compares with nothing
	}
	return o.DB.InTx(ctx, func(ctx context.Context) (*models.Response, error) {
		err := o.DB.AttachFiles(ctx, db.AttachFilesParams{Ids: files, ResponseID: &response.ID})
		if err != nil {
			return nil, err
		}
		err = o.DB.DetachFiles(ctx, db.DetachFilesParams{ResponseID: &response.ID, Kept: files})
		if err != nil {
			return nil, err
		}
		return o.DB.UpdateAnswers(ctx, db.UpdateAnswersParams{ID: response.ID, Answers: way.Answers, EditedAt: editedAt})
	})
}
