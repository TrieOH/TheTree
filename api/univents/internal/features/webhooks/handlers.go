package webhooks

import (
	"context"

	"github.com/TrieOH/ts/kit/httpserver"

	"univents/errs"
	"univents/internal/openapi"
)

type Handlers struct {
	ops *Operations
}

func NewHandlers(ops *Operations) *Handlers { return &Handlers{ops: ops} }

func (h *Handlers) ReceivePayssageWebhook(ctx context.Context, req openapi.ReceivePayssageWebhookRequestObject) (openapi.ReceivePayssageWebhookResponseObject, error) {
	raw := httpserver.RawRequestFrom(ctx)
	if raw == nil || req.Body == nil {
		return nil, errs.ErrInvalidRequest
	}
	err := h.ops.Receive(ctx, ReceiveInput{
		IntentID:     req.Body.IntentId,
		EventType:    req.Body.EventType,
		RawBody:      raw.Body,
		Signature:    raw.Req.Header.Get("X-Payssage-Signature"),
		StatusReason: req.Body.StatusDetail,
	})
	if err != nil {
		return nil, err
	}
	return openapi.ReceivePayssageWebhook204Response{}, nil
}
