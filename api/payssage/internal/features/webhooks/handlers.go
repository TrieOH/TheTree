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
	err := h.receive(ctx, req.Provider, false)
	if err != nil {
		return nil, err
	}
	return openapi.ReceiveWebhook204Response{}, nil
}

func (h *Handlers) ReceiveSandboxWebhook(ctx context.Context, req openapi.ReceiveSandboxWebhookRequestObject) (openapi.ReceiveSandboxWebhookResponseObject, error) {
	err := h.receive(ctx, req.Provider, true)
	if err != nil {
		return nil, err
	}
	return openapi.ReceiveSandboxWebhook204Response{}, nil
}

func (h *Handlers) receive(ctx context.Context, provider string, sandbox bool) error {
	raw := httpserver.RawRequestFrom(ctx)
	if raw == nil {
		return errs.ErrInvalidRequest
	}
	return h.ops.Receive(ctx, models.ReceiveWebhookInput{Provider: provider, Sandbox: sandbox, Request: raw.Req, RawBody: raw.Body})
}
