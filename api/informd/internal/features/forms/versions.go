package forms

import (
	"context"
	"fmt"
	"reflect"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/features/audit_log"
	"Informd/internal/features/webhooks"
	"Informd/internal/rules/respondents"
	"Informd/models"

	"github.com/TrieOH/ts/kit/fielderr"
	"github.com/TrieOH/ts/kit/validator"
)

func (o *Operations) GetDraft(ctx context.Context, formID uuid.UUID) (*models.Draft, error) {
	_, err := o.Authz.Form(ctx, formID, models.RoleMember)
	if err != nil {
		return nil, err
	}
	draft, err := o.DB.GetDraft(ctx, formID)
	if err != nil {
		return nil, err
	}
	return &models.Draft{Revision: draft.DraftRevision, Definition: draft.Draft}, o.Files.Show(ctx, &draft.Draft)
}

// SaveDraft replaces the whole draft. One made from an older revision is
// refused, so nobody's work is lost in silence.
func (o *Operations) SaveDraft(ctx context.Context, formID uuid.UUID, body models.SaveDraftInput) (*models.Draft, error) {
	_, err := o.Authz.Form(ctx, formID, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	definition := body.Definition
	definition.Fill()
	problems := definition.Problems()
	missing, err := o.Files.Missing(ctx, &definition)
	if err != nil {
		return nil, err
	}
	problems = append(problems, missing...)
	if len(problems) > 0 {
		return nil, &validator.Error{Fields: problems}
	}
	revision, err := o.DB.SaveDraft(ctx, db.SaveDraftParams{ID: formID, Draft: definition, Revision: body.Revision})
	if err != nil {
		return nil, err
	}
	if revision == nil {
		return nil, errs.ErrDraftChanged
	}
	o.edited(ctx, formID, nil)
	return &models.Draft{Revision: *revision, Definition: definition}, o.Files.Show(ctx, &definition)
}

// PublishForm makes the draft the version people answer. The first one opens
// the form.
func (o *Operations) PublishForm(ctx context.Context, formID uuid.UUID) (*models.Form, error) {
	caller, err := o.Authz.Form(ctx, formID, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	var outbox webhooks.Outbox
	event := audit_log.Event{Action: models.AuditFormPublished, FormID: &formID, Target: &formID}
	var form *models.Form
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		form, err = o.DB.LockForm(ctx, formID)
		if err != nil {
			return err
		}
		if form.Status == models.FormStatusArchived {
			return &errs.WrongFormStatusError{FormStatus: string(form.Status)}
		}
		draft, err := o.DB.GetDraft(ctx, formID)
		if err != nil {
			return err
		}
		versions, err := o.DB.ListFormVersions(ctx, formID)
		if err != nil {
			return err
		}
		err = publishable(&draft.Draft, form.Settings, versions)
		if err != nil {
			return err
		}
		number := len(versions) + 1
		err = o.DB.CreateFormVersion(ctx, db.CreateFormVersionParams{FormID: formID, Number: number, Definition: draft.Draft, PublishedBy: &caller.ID})
		if err != nil {
			return err
		}
		event.After = audit_log.Fields{"version": number}
		form, err = o.DB.SetFormVersion(ctx, db.SetFormVersionParams{ID: formID, Version: &number})
		if err != nil {
			return err
		}
		return o.Events.Save(ctx, &outbox, webhooks.OfForm(models.EventFormPublished, form))
	})
	if err == nil {
		o.Events.Send(ctx, outbox)
	}
	return o.one(ctx, form, err)
}

// publishable checks a draft against the versions before it, the newest first.
func publishable(draft *models.Definition, settings models.FormSettings, versions []models.FormVersion) error {
	if !draft.Asks() {
		return errs.ErrNothingToAsk
	}
	if len(versions) > 0 && reflect.DeepEqual(*draft, versions[0].Definition) {
		return errs.ErrNothingChanged
	}
	problems := draft.PublishProblems()
	if settings.Anonymous {
		problems = append(problems, draft.Reveals()...)
	}
	if len(problems) > 0 {
		return &validator.Error{Fields: problems}
	}
	// A question that kept its ID keeps its answers, so they must still fit.
	for _, version := range versions {
		before := version.Definition.Questions()
		for i, page := range draft.Pages {
			for j := range page.Questions {
				q := &page.Questions[j]
				if old := before[q.ID]; old != nil && !old.SameKind(q) {
					problems = append(problems, fielderr.Field{
						Field:   fmt.Sprintf("pages[%d].questions[%d].type", i, j),
						Message: fmt.Sprintf("version %d asked this as another type; make it a new question instead", version.Number),
					})
				}
			}
		}
		if len(problems) > 0 {
			return &validator.Error{Fields: problems}
		}
	}
	return nil
}

func (o *Operations) ListFormVersions(ctx context.Context, formID uuid.UUID) ([]models.FormVersionSummary, error) {
	_, err := o.Authz.Form(ctx, formID, models.RoleMember)
	if err != nil {
		return nil, err
	}
	return o.DB.ListFormVersionSummaries(ctx, formID)
}

func (o *Operations) GetFormVersion(ctx context.Context, formID uuid.UUID, number int) (*models.FormVersion, error) {
	_, err := o.Authz.Form(ctx, formID, models.RoleMember)
	if err != nil {
		return nil, err
	}
	version, err := o.DB.GetFormVersion(ctx, db.GetFormVersionParams{FormID: formID, Number: number})
	if err != nil {
		return nil, err
	}
	return version, o.Files.Show(ctx, &version.Definition)
}

// CheckDraft tries the draft out: nothing is saved.
func (o *Operations) CheckDraft(ctx context.Context, formID uuid.UUID, body models.CheckAnswersInput) (*models.AnswerCheck, error) {
	draft, err := o.GetDraft(ctx, formID)
	if err != nil {
		return nil, err
	}
	return new(draft.Check(body.Answers, body.PageID)), nil
}

func (o *Operations) GetAnswerableForm(ctx context.Context, formID uuid.UUID) (*models.AnswerableForm, error) {
	form, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return nil, err
	}
	err = respondents.OnTime(form)
	if err != nil {
		return nil, err
	}
	who, err := o.People.Allowed(ctx, form)
	if err != nil {
		return nil, err
	}
	full, err := o.People.Full(ctx, form)
	if err != nil {
		return nil, err
	}
	if full {
		return nil, errs.ErrFormTookAll
	}
	version, err := o.DB.GetFormVersion(ctx, db.GetFormVersionParams{FormID: formID, Number: *who.Version(form)})
	if err != nil {
		return nil, err
	}
	err = o.Files.Show(ctx, &version.Definition)
	if err != nil {
		return nil, err
	}
	shown := &models.AnswerableForm{Definition: version.Definition, ID: form.ID, Title: form.Title, Version: version.Number, Settings: form.Settings}
	if who.Session != nil {
		shown.Prepared = &models.PreparedAnswers{Answers: who.Session.Answers, Locked: who.Session.Locked, ExpiresAt: who.Session.ExpiresAt, ReturnURL: who.Session.ReturnURL}
		shown.AlreadyAnswered = who.Session.UsedAt != nil
	}
	if form.Settings.Once && !shown.AlreadyAnswered {
		shown.AlreadyAnswered, err = o.DB.HasAnswered(ctx, db.HasAnsweredParams{FormID: formID, Person: who.Person, Topic: who.Topic})
	}
	return shown, err
}
