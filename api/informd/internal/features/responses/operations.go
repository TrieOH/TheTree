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
	"Informd/internal/features/tags"
	"Informd/internal/features/webhooks"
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
	Events *webhooks.Emitter
	Email  email.Sender
	// Copies holds back how many copies a form sends by email.
	Copies *respondents.Limit
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// CheckAnswers says how someone is doing while they answer: what is wrong so
// far, what shows and which page comes next.
func (o *Operations) CheckAnswers(ctx context.Context, formID uuid.UUID, body models.CheckAnswersInput) (*models.AnswerCheck, error) {
	_, version, who, err := o.People.Answering(ctx, formID, body.Version)
	if err != nil {
		return nil, err
	}
	return new(version.Definition.Check(who.Session.Fill(&version.Definition, body.Answers), body.PageID)), nil
}

func (o *Operations) SubmitResponse(ctx context.Context, formID uuid.UUID, body models.SubmitResponseInput) (*models.SentResponse, error) {
	if !o.People.Take(ctx, o.Limit, formID) {
		return nil, httpserver.ErrRateLimited
	}
	form, version, who, err := o.People.Answering(ctx, formID, body.Version)
	if err != nil {
		return nil, err
	}
	way, problems := version.Definition.CheckAnswers(who.Session.Fill(&version.Definition, body.Answers))
	if form.Settings.Anonymous && body.Email != nil {
		problems = append(problems, fielderr.Field{Field: "email", Message: "this form is anonymous, so it doesn't take an email"})
	}
	if len(problems) > 0 {
		return nil, &validator.Error{Fields: problems}
	}

	response := db.CreateResponseParams{
		ID: uuid.NewV7(), At: time.Now(), FormID: formID, Version: version.Number, Answers: way.Answers, Hidden: version.Definition.HiddenValues(who.Session.FillHidden(body.Hidden)),
		Email: (*string)(body.Email), Respondent: who.Who, Person: who.Person, Topic: who.Topic, Once: form.Settings.Once,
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
	created, err := o.create(ctx, form, response, way, who.Session)
	if err != nil {
		return nil, err
	}
	if created == nil {
		created, err = o.repeated(ctx, &response) // the same one arrived at the same moment
		return o.sent(created), err
	}
	o.queueCopy(ctx, form, who.Who, created)
	return o.sent(created), nil
}

// create saves a response with its files. Nothing comes back when its key was
// used already.
func (o *Operations) create(ctx context.Context, form *models.Form, response db.CreateResponseParams, way models.Way, session *models.FormSession) (*models.Response, error) {
	files, problems, err := o.Files.Sent(ctx, form.ID, nil, way)
	if err != nil {
		return nil, err
	}
	if len(problems) > 0 {
		return nil, &validator.Error{Fields: problems}
	}
	var outbox webhooks.Outbox
	created, err := o.DB.InTx(ctx, func(ctx context.Context) (*models.Response, error) {
		err := o.still(ctx, form)
		if err != nil {
			return nil, err
		}
		created, err := o.DB.CreateResponse(ctx, response)
		if err != nil || created == nil {
			return created, err
		}
		err = o.DB.DeleteUnfinished(ctx, db.DeleteUnfinishedParams{FormID: form.ID, ID: o.People.Unfinished(ctx), Person: response.Person, Topic: response.Topic})
		if err == nil && session != nil {
			err = o.finish(ctx, form, session, created)
		}
		if err == nil && len(files) > 0 {
			err = o.DB.AttachFiles(ctx, db.AttachFilesParams{Ids: files, ResponseID: &created.ID})
		}
		if err != nil {
			return nil, err
		}
		return created, o.Events.Save(ctx, &outbox, webhooks.OfResponse(models.EventResponseSent, form, created.ID, session))
	})
	if err != nil {
		return nil, err
	}
	o.Events.Send(ctx, outbox)
	return created, nil
}

// finish marks an app's session as used, and gives the response its tags. Two
// sends of one session can't both get here.
func (o *Operations) finish(ctx context.Context, form *models.Form, session *models.FormSession, created *models.Response) error {
	use := db.UseFormSessionParams{ID: session.ID, UsedAt: created.FinishedAt, ResponseID: &created.ID}
	if form.Settings.Anonymous {
		use.ResponseID = nil // the session says who it was for
	}
	err := o.DB.UseFormSession(ctx, use)
	if err != nil || len(session.Tags) == 0 {
		return err
	}
	_, ids, err := tags.Make(ctx, o.DB, form, session.Tags)
	if err != nil {
		return err
	}
	return o.DB.AddResponseTags(ctx, db.AddResponseTagsParams{ResponseID: created.ID, TagIds: ids})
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
