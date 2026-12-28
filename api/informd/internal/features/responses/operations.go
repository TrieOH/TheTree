package responses

import (
	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/models"
	"context"
	"encoding/json"
	"uuid"
)

type Deps struct {
	DB *db.DB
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

	return o.DB.WithTx(ctx, func(ctx context.Context) error {
		var responderID *uuid.UUID
		if req.Email != nil {
			responder, err := o.responder(ctx, string(*req.Email))
			if err != nil {
				return err
			}
			responderID = &responder.ID
		}
		response, err := o.DB.CreateResponse(ctx, db.CreateResponseParams{FormID: form.ID, ResponderID: responderID, Email: (*string)(req.Email)})
		if err != nil {
			return err
		}
		answers := make([]db.BatchUpsertAnswersParams, 0, len(*req.Answers))
		for _, a := range *req.Answers {
			answer := db.BatchUpsertAnswersParams{ResponseID: response.ID, FieldID: &a.FieldID}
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
	if err == nil && responder == nil {
		return o.DB.CreateResponder(ctx, db.CreateResponderParams{Email: email})
	}
	return responder, err
}
