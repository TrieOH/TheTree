package responses

import (
	"context"
	"reflect"
	"time"
	"uuid"

	"lib/crypto"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/gen/jobs"
	"Informd/internal/features/audit_log"
	"Informd/internal/features/files"
	"Informd/internal/rules/authz"
	"Informd/internal/rules/respondents"
	"Informd/models"

	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/fielderr"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/validator"
)

type Deps struct {
	DB     *db.DB
	Authz  *authz.Service
	Audit  *audit_log.Log
	People *respondents.Service
	Limit  *respondents.Limit
	Files  *files.Operations
	Queue  *jobs.Queue
	Email  email.Sender
	// Copies holds back how many copies a form sends by email.
	Copies *respondents.Limit
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// CheckAnswers says how someone is doing while they answer: what is wrong so
// far, what shows and which page comes next.
func (o *Operations) CheckAnswers(ctx context.Context, formID uuid.UUID, body models.CheckAnswersInput) (*models.AnswerCheck, error) {
	_, version, _, err := o.People.Answering(ctx, formID, body.Version)
	if err != nil {
		return nil, err
	}
	return new(version.Definition.Check(body.Answers, body.PageID)), nil
}

func (o *Operations) SubmitResponse(ctx context.Context, formID uuid.UUID, body models.SubmitResponseInput) (*models.SentResponse, error) {
	if !o.Limit.Take(ctx, formID) {
		return nil, httpserver.ErrRateLimited
	}
	form, version, who, err := o.People.Answering(ctx, formID, body.Version)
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
		ID: uuid.NewV7(), At: time.Now(), FormID: formID, Version: version.Number, Answers: way.Answers, Hidden: version.Definition.HiddenValues(body.Hidden),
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
			return o.sent(saved), err
		}
	}
	created, err := o.create(ctx, form, response, way)
	if err != nil {
		return nil, err
	}
	if created == nil {
		created, err = o.repeated(ctx, &response) // the same one arrived at the same moment
		return o.sent(created), err
	}
	o.queueCopy(ctx, form, who, created)
	return o.sent(created), nil
}

// create saves a response with its files. Nothing comes back when its key was
// used already.
func (o *Operations) create(ctx context.Context, form *models.Form, response db.CreateResponseParams, way models.Way) (*models.Response, error) {
	files, problems, err := o.Files.Sent(ctx, form.ID, nil, way)
	if err != nil {
		return nil, err
	}
	if len(problems) > 0 {
		return nil, &validator.Error{Fields: problems}
	}
	return o.DB.InTx(ctx, func(ctx context.Context) (*models.Response, error) {
		err := o.still(ctx, form)
		if err != nil {
			return nil, err
		}
		created, err := o.DB.CreateResponse(ctx, response)
		if err != nil || created == nil {
			return created, err
		}
		err = o.DB.DeleteUnfinished(ctx, db.DeleteUnfinishedParams{FormID: form.ID, ID: o.People.Unfinished(ctx), Person: response.Person})
		if err != nil || len(files) == 0 {
			return created, err
		}
		return created, o.DB.AttachFiles(ctx, db.AttachFilesParams{Ids: files, ResponseID: &created.ID})
	})
}

// still holds the form until the response is saved, and checks that it takes
// one more and wasn't changed since it was read: its last place can't go
// twice, and a name can't end up in a form that just became anonymous.
func (o *Operations) still(ctx context.Context, before *models.Form) error {
	hold := o.DB.ShareForm
	if before.Settings.MaxResponses != nil {
		hold = o.DB.LockForm
	}
	form, err := hold(ctx, before.ID)
	if err != nil {
		return err
	}
	err = respondents.OnTime(form)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(form.Settings, before.Settings) {
		return errs.ErrSettingsChanged
	}
	full, err := o.People.Full(ctx, form)
	if err == nil && full {
		return errs.ErrFormTookAll
	}
	return err
}

func (o *Operations) sent(response *models.Response) *models.SentResponse {
	if response == nil {
		return nil
	}
	return &models.SentResponse{Response: *response, Token: o.People.ResponseToken(response.ID)}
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
	page, err := models.NewPage(limit, func(r *models.Response) uuid.UUID { return r.ID }, func(limit int) ([]models.Response, error) {
		return o.DB.ListResponsesByForm(ctx, db.ListResponsesByFormParams{FormID: formID, Cursor: cursor, MaxRows: limit})
	})
	if err != nil {
		return nil, err
	}
	received, err := o.received(ctx, page.Items...)
	return &models.ResponsePage{Items: received, NextCursor: page.NextCursor}, err
}
