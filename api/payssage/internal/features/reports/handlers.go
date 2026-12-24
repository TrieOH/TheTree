package reports

import (
	"context"

	"payssage/internal/openapi"
)

// Handlers are written by hand, because these answer CSV.
type Handlers struct {
	ops *Operations
}

func NewHandlers(ops *Operations) *Handlers { return &Handlers{ops: ops} }

func (h *Handlers) ExportPayments(ctx context.Context, req openapi.ExportPaymentsRequestObject) (openapi.ExportPaymentsResponseObject, error) {
	file, err := h.ops.ExportPayments(ctx, req.WalletId)
	if err != nil {
		return nil, err
	}
	return openapi.ExportPayments200TextcsvResponse{Body: file, ContentLength: int64(file.Len())}, nil
}
