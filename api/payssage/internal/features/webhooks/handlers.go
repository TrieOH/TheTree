package webhooks

import (
	"context"

	"github.com/TrieOH/ts/kit/httpserver"

	"payssage/errs"
	"payssage/internal/openapi"
	"payssage/models"
)

type Handlers struct {
	ops *Operations
}

func NewHandlers(ops *Operations) *Handlers { return &Handlers{ops: ops} }

func (h *Handlers) ReceiveWebhook(ctx context.Context, req openapi.ReceiveWebhookRequestObject) (openapi.ReceiveWebhookResponseObject, error) {
	raw := httpserver.RawRequestFrom(ctx)
	if raw == nil {
		return nil, errs.ErrInvalidRequest
	}
	err := h.ops.Receive(ctx, models.ReceiveWebhookInput{
		Provider: req.Provider,
		Request:  raw.Req,
		RawBody:  raw.Body,
	})
	if err != nil {
		return nil, err
	}
	return openapi.ReceiveWebhook204Response{}, nil
}
