package responses

import (
	"Informd/errs"
	"Informd/internal/sqlc"
	"Informd/models"
	"context"
	"encoding/json"
	"errors"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

type Deps struct {
	DB *sqlc.DB
	Tx database.TxRunner
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) SubmitResponse(ctx context.Context, req models.SubmitResponseInput) error {
	form, err := o.DB.GetFormByID(ctx, req.FormID)
	if err != nil {
		return err
	}
	if form.Status != models.FormStatusOpen {
		return errs.ErrFormNotOpenForResponses
	}

	return o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var responderID *uuid.UUID
		if req.Email != nil {
			responder, err := o.responder(ctx, *req.Email)
			if err != nil {
				return err
			}
			responderID = &responder.ID
		}
		response, err := o.DB.CreateResponse(ctx, sqlc.CreateResponseParams{FormID: form.ID, ResponderID: responderID, Email: req.Email})
		if err != nil {
			return err
		}
		answers := make([]sqlc.BatchUpsertAnswersParams, 0, len(*req.Answers))
		for _, a := range *req.Answers {
			answer := sqlc.BatchUpsertAnswersParams{ResponseID: response.ID, FieldID: &a.FieldID}
			if a.Answer != nil {
				raw, err := json.Marshal(a.Answer)
				if err != nil {
					return err
				}
				answer.Answer = new(json.RawMessage(raw))
			}
			answers = append(answers, answer)
		}
		err = o.DB.BatchUpsertAnswers(ctx, answers)
		if err != nil {
			return err
		}
		return o.DB.FinishResponse(ctx, response.ID)
	})
}

// responder is the one with this email, made on their first response.
func (o *Operations) responder(ctx context.Context, email string) (*models.Responder, error) {
	responder, err := o.DB.GetResponderByEmail(ctx, email)
	if errors.Is(err, database.ErrNotFound) {
		return o.DB.CreateResponder(ctx, sqlc.CreateResponderParams{Email: email})
	}
	return responder, err
}
