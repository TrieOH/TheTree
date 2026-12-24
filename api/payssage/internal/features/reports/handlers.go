package reports

import (
	"context"

	"payssage/internal/openapi"
	"payssage/models"
)

// Handlers are written by hand, because these answer CSV.
type Handlers struct {
	ops *Operations
}

func NewHandlers(ops *Operations) *Handlers { return &Handlers{ops: ops} }

func (h *Handlers) ExportPayments(ctx context.Context, req openapi.ExportPaymentsRequestObject) (openapi.ExportPaymentsResponseObject, error) {
	file, err := h.ops.ExportPayments(ctx, req.WalletId, models.ReportFilter{
		GroupID: req.Params.GroupId, Since: req.Params.Since, Until: req.Params.Until, Sandbox: req.Params.Sandbox,
	})
	if err != nil {
		return nil, err
	}
	return openapi.ExportPayments200TextcsvResponse{Body: file, ContentLength: int64(file.Len())}, nil
}

func (h *Handlers) ExportSellers(ctx context.Context, req openapi.ExportSellersRequestObject) (openapi.ExportSellersResponseObject, error) {
	file, err := h.ops.ExportSellers(ctx, req.WalletId, models.ReportFilter{
		GroupID: req.Params.GroupId, Since: req.Params.Since, Until: req.Params.Until, Sandbox: req.Params.Sandbox,
	})
	if err != nil {
		return nil, err
	}
	return openapi.ExportSellers200TextcsvResponse{Body: file, ContentLength: int64(file.Len())}, nil
}

func (h *Handlers) ReportSellers(ctx context.Context, req openapi.ReportSellersRequestObject) (openapi.ReportSellersResponseObject, error) {
	report, err := h.ops.ReportSellers(ctx, req.WalletId, models.ReportFilter{
		GroupID: req.Params.GroupId, Since: req.Params.Since, Until: req.Params.Until, Sandbox: req.Params.Sandbox,
	})
	if err != nil {
		return nil, err
	}
	return openapi.ReportSellers200JSONResponse{Items: report}, nil
}
