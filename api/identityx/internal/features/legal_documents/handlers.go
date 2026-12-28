package legal_documents

import (
	"IdentityX/gen/openapi"
	"bytes"
	"context"
)

// Handlers answers the two exports by hand: they are CSV, which the generated
// handlers can't write.
type Handlers struct{ ops *Operations }

func NewHandlers(ops *Operations) *Handlers { return &Handlers{ops: ops} }

func (h *Handlers) ExportPlatformLegalAcceptances(ctx context.Context, req openapi.ExportPlatformLegalAcceptancesRequestObject) (openapi.ExportPlatformLegalAcceptancesResponseObject, error) {
	csv, err := h.ops.ExportPlatformLegalAcceptances(ctx, req.Kind)
	if err != nil {
		return nil, err
	}
	return openapi.ExportPlatformLegalAcceptances200TextcsvResponse{Body: bytes.NewReader(csv), ContentLength: int64(len(csv))}, nil
}

func (h *Handlers) ExportProjectLegalAcceptances(ctx context.Context, req openapi.ExportProjectLegalAcceptancesRequestObject) (openapi.ExportProjectLegalAcceptancesResponseObject, error) {
	csv, err := h.ops.ExportProjectLegalAcceptances(ctx, req.ProjectId, req.Kind)
	if err != nil {
		return nil, err
	}
	return openapi.ExportProjectLegalAcceptances200TextcsvResponse{Body: bytes.NewReader(csv), ContentLength: int64(len(csv))}, nil
}
