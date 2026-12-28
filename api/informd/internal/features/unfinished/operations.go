// Package unfinished is saving a form halfway, to finish it later.
package unfinished

import (
	"context"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/features/files"
	"Informd/internal/rules/respondents"
	"Informd/models"

	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/jobs"
)

type Deps struct {
	DB     *db.DB
	People *respondents.Service
	Limit  *respondents.Limit
	Files  *files.Operations
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.Daily("unfinished.cleanup", o.DeleteOld)}
}

// DeleteOld deletes what nobody came back for.
func (o *Operations) DeleteOld(ctx context.Context) error { return o.DB.DeleteOldUnfinished(ctx) }

// shown adds what its owner needs to go on with it.
func (o *Operations) shown(ctx context.Context, saved *models.Unfinished, version *models.FormVersion) (*models.UnfinishedForm, error) {
	form := &models.UnfinishedForm{Unfinished: *saved, Definition: version.Definition, Token: o.People.UnfinishedToken(saved.ID)}
	return form, o.Files.Show(ctx, &form.Definition)
}

func (o *Operations) SaveUnfinished(ctx context.Context, formID uuid.UUID, body models.SaveUnfinishedInput) (*models.UnfinishedForm, error) {
	if !o.People.Take(ctx, o.Limit, formID) {
		return nil, httpserver.ErrRateLimited
	}
	_, version, who, err := o.People.Answering(ctx, formID, body.Version)
	if err != nil {
		return nil, err
	}
	questions := version.Definition.Questions()
	for id := range body.Answers {
		if questions[id] == nil {
			delete(body.Answers, id) // it isn't a place to keep anything else
		}
	}
	var saved *models.Unfinished
	id := o.People.Unfinished(ctx)
	if id != nil && who.Person == nil {
		saved, err = o.DB.UpdateUnfinished(ctx, db.UpdateUnfinishedParams{ID: *id, FormID: formID, Version: version.Number, Answers: body.Answers, PageID: body.PageID})
		if err != nil {
			return nil, err
		}
	}
	if saved == nil {
		saved, err = o.DB.SaveUnfinished(ctx, db.SaveUnfinishedParams{
			ID: uuid.New(), FormID: formID, Version: version.Number, Person: who.Person, Topic: who.Topic, Answers: body.Answers, PageID: body.PageID,
		})
		if err != nil {
			return nil, err
		}
	}
	return o.shown(ctx, saved, version)
}

func (o *Operations) GetUnfinished(ctx context.Context, formID uuid.UUID) (*models.UnfinishedForm, error) {
	_, _, who, err := o.People.Answering(ctx, formID, nil)
	if err != nil {
		return nil, err
	}
	id := o.People.Unfinished(ctx)
	if id == nil && who.Person == nil {
		return nil, errs.ErrUnfinishedNotFound
	}
	saved, err := o.DB.GetUnfinished(ctx, db.GetUnfinishedParams{FormID: formID, ID: id, Person: who.Person, Topic: who.Topic})
	if err != nil {
		return nil, err
	}
	version, err := o.DB.GetFormVersion(ctx, db.GetFormVersionParams{FormID: formID, Number: saved.Version})
	if err != nil {
		return nil, err
	}
	return o.shown(ctx, saved, version)
}

func (o *Operations) DeleteUnfinished(ctx context.Context, formID uuid.UUID) error {
	who, err := o.People.Of(ctx, formID)
	if err != nil {
		return err
	}
	return o.DB.DeleteUnfinished(ctx, db.DeleteUnfinishedParams{FormID: formID, ID: o.People.Unfinished(ctx), Person: who.Person, Topic: who.Topic})
}
