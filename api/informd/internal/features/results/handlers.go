package results

import (
	"context"

	"Informd/gen/openapi"
	"Informd/models"
)

// Handlers are written by hand, because one of them answers CSV.
type Handlers struct {
	ops *Operations
}

func NewHandlers(ops *Operations) *Handlers { return &Handlers{ops: ops} }

func (h *Handlers) GetResults(ctx context.Context, req openapi.GetResultsRequestObject) (openapi.GetResultsResponseObject, error) {
	p := req.Params
	results, err := h.ops.GetResults(ctx, req.FormId, models.ResponseFilter{
		TagID: p.TagId, ExternalTagID: p.ExternalTagId, Since: p.Since, Until: p.Until,
		RespondentID: p.RespondentId, Email: p.Email, QuestionID: p.QuestionId, Answer: p.Answer,
	})
	if err != nil {
		return nil, err
	}
	return openapi.GetResults200JSONResponse(*results), nil
}

func (h *Handlers) ExportResponses(ctx context.Context, req openapi.ExportResponsesRequestObject) (openapi.ExportResponsesResponseObject, error) {
	p := req.Params
	file, err := h.ops.ExportResponses(ctx, req.FormId, models.ResponseFilter{
		TagID: p.TagId, ExternalTagID: p.ExternalTagId, Since: p.Since, Until: p.Until,
		RespondentID: p.RespondentId, Email: p.Email, QuestionID: p.QuestionId, Answer: p.Answer,
	})
	if err != nil {
		return nil, err
	}
	return openapi.ExportResponses200TextcsvResponse{Body: file, ContentLength: int64(file.Len())}, nil
}
