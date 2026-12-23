// Package responses is the responses feature: its repo, handlers and
// operations. Build wires it.
package responses

import (
	"Informd/errs"
	"Informd/models"
	"Informd/ports"
	"context"
	"encoding/json"
	"errors"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/xslices"
)

type Deps struct {
	Responders ports.ResponderRepo
	Responses  ports.ResponseRepo
	Answers    ports.AnswerRepo
	Forms      ports.FormsRepo
	// Tx opens the transaction the response submit runs in; threaded
	// from boot, no package-level runner.
	Tx database.TxRunner
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// SubmitResponse encodes the request's answers, then submits them through
// Submit.
func (o *Operations) SubmitResponse(ctx context.Context, req models.SubmitResponseInput) error {
	answers := make([]models.SubmitAnswerInput, 0, len(*req.Answers))
	for _, a := range *req.Answers {
		raw := jsonMarshal(a.Answer)
		answers = append(answers, models.SubmitAnswerInput{
			FieldID: &a.FieldID,
			Answer:  raw,
		})
	}
	return o.Submit(ctx, models.SubmitInput{
		FormID:  req.FormID,
		Email:   req.Email,
		Answers: answers,
	})
}

func jsonMarshal(v *map[string]any) *json.RawMessage {
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	raw := new(json.RawMessage(b))
	return raw
}

func (o *Operations) Submit(ctx context.Context, payload models.SubmitInput) error {
	form, err := o.Forms.GetByID(ctx, payload.FormID)
	if err != nil {
		return err
	}

	if form.Status != models.FormStatusOpen {
		return errs.ErrFormNotOpenForResponses
	}

	var responderID *uuid.UUID
	return o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if payload.Email != nil {
			responder, err := o.Responders.GetByEmail(ctx, *payload.Email)
			if err != nil && !errors.Is(err, database.ErrNotFound) {
				return err
			}
			if errors.Is(err, database.ErrNotFound) {
				responder, err = o.Responders.Create(ctx, models.Responder{
					Email: *payload.Email,
				})
				if err != nil {
					return err
				}
			}
			responderID = &responder.ID
		}
		response, err := o.Responses.Create(ctx, models.Response{
			FormID:      form.ID,
			InviteID:    nil,
			ResponderID: responderID,
			Email:       payload.Email,
		})
		if err != nil {
			return err
		}

		for i := range payload.Answers {
			payload.Answers[i].ResponseID = response.ID
		}

		err = o.Answers.BatchUpsert(ctx, xslices.MapSlice(payload.Answers, models.SubmitAnswerInputToAnswer))
		if err != nil {
			return err
		}

		return o.Responses.Finish(ctx, response.ID)
	})
}
