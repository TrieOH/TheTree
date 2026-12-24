package legal_documents

import (
	"IdentityX/internal/openapi"
	"bytes"
	"context"
)

// The two exports answer CSV, which the generated handlers can't.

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
