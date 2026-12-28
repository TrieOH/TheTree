package responses

import (
	"context"
	"time"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/features/webhooks"
	"Informd/internal/rules/respondents"
	"Informd/models"

	"github.com/TrieOH/ts/kit/validator"
)

// mine is the response of whoever is asking, and the version they answered.
func (o *Operations) mine(ctx context.Context, formID uuid.UUID) (*models.Form, *models.Response, *models.FormVersion, *respondents.Answerer, error) {
	form, _, who, err := o.People.Answering(ctx, formID, nil)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	id := o.People.Response(ctx)
	if id == nil && who.Session != nil {
		id = who.Session.ResponseID
	}
	if id == nil && who.Person == nil {
		return nil, nil, nil, nil, errs.ErrResponseNotFound
	}
	response, err := o.DB.GetMyResponse(ctx, db.GetMyResponseParams{FormID: formID, ID: id, Person: who.Person, Topic: who.Topic})
	if err != nil {
		return nil, nil, nil, nil, err
	}
	version, err := o.DB.GetFormVersion(ctx, db.GetFormVersionParams{FormID: formID, Number: response.Version})
	return form, response, version, who, err
}

func (o *Operations) GetMyResponse(ctx context.Context, formID uuid.UUID) (*models.MyResponse, error) {
	_, response, version, _, err := o.mine(ctx, formID)
	if err != nil {
		return nil, err
	}
	mine := &models.MyResponse{SentResponse: *o.sent(response), Asked: version.Definition}
	return mine, o.Files.Show(ctx, &mine.Asked)
}

func (o *Operations) EditMyResponse(ctx context.Context, formID uuid.UUID, body models.EditMyResponseInput) (*models.SentResponse, error) {
	form, response, version, who, err := o.mine(ctx, formID)
	if err != nil {
		return nil, err
	}
	if !form.Settings.Editable {
		return nil, errs.ErrNotEditable
	}
	way, problems := version.Definition.CheckAnswers(who.Session.Fill(&version.Definition, body.Answers))
	if len(problems) > 0 {
		return nil, &validator.Error{Fields: problems}
	}
	at := time.Now()
	if form.Settings.Anonymous {
		at = at.UTC().Truncate(24 * time.Hour)
	}
	files, err := o.newFiles(ctx, response, way)
	if err != nil {
		return nil, err
	}
	var outbox webhooks.Outbox
	edited, err := o.DB.InTx(ctx, func(ctx context.Context) (*models.Response, error) {
		err := o.swapFiles(ctx, response.ID, files)
		if err != nil {
			return nil, err
		}
		edited, err := o.DB.UpdateAnswers(ctx, db.UpdateAnswersParams{ID: response.ID, Answers: way.Answers, EditedAt: &at})
		if err != nil {
			return nil, err
		}
		return edited, o.Events.Save(ctx, &outbox, webhooks.OfResponse(models.EventResponseEdited, form, response.ID, who.Session))
	})
	if err == nil {
		o.Events.Send(ctx, outbox)
	}
	return o.sent(edited), err
}

// newFiles are the files a response will have with other answers, once they
// were checked.
func (o *Operations) newFiles(ctx context.Context, response *models.Response, way models.Way) ([]uuid.UUID, error) {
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
	return files, nil
}

// swapFiles gives a response these files and no others, in the transaction
// that changes its answers.
func (o *Operations) swapFiles(ctx context.Context, responseID uuid.UUID, files []uuid.UUID) error {
	err := o.DB.AttachFiles(ctx, db.AttachFilesParams{Ids: files, ResponseID: &responseID})
	if err != nil {
		return err
	}
	return o.DB.DetachFiles(ctx, db.DetachFilesParams{ResponseID: &responseID, Kept: files})
}
