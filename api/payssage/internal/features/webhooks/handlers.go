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
	err := h.receive(ctx, req.Provider, models.AppKey{})
	if err != nil {
		return nil, err
	}
	return openapi.ReceiveWebhook204Response{}, nil
}

func (h *Handlers) ReceiveSandboxWebhook(ctx context.Context, req openapi.ReceiveSandboxWebhookRequestObject) (openapi.ReceiveSandboxWebhookResponseObject, error) {
	err := h.receive(ctx, req.Provider, models.AppKey{Sandbox: true})
	if err != nil {
		return nil, err
	}
	return openapi.ReceiveSandboxWebhook204Response{}, nil
}

func (h *Handlers) ReceiveCollectorWebhook(ctx context.Context, req openapi.ReceiveCollectorWebhookRequestObject) (openapi.ReceiveCollectorWebhookResponseObject, error) {
	err := h.receive(ctx, "", models.AppKey{CollectorID: &req.CollectorId})
	if err != nil {
		return nil, err
	}
	return openapi.ReceiveCollectorWebhook204Response{}, nil
}

func (h *Handlers) ReceiveCollectorSandboxWebhook(ctx context.Context, req openapi.ReceiveCollectorSandboxWebhookRequestObject) (openapi.ReceiveCollectorSandboxWebhookResponseObject, error) {
	err := h.receive(ctx, "", models.AppKey{Sandbox: true, CollectorID: &req.CollectorId})
	if err != nil {
		return nil, err
	}
	return openapi.ReceiveCollectorSandboxWebhook204Response{}, nil
}

func (h *Handlers) receive(ctx context.Context, provider string, app models.AppKey) error {
	raw := httpserver.RawRequestFrom(ctx)
	if raw == nil {
		return errs.ErrInvalidRequest
	}
	return h.ops.Receive(ctx, models.ReceiveWebhookInput{Provider: provider, App: app, Request: raw.Req, RawBody: raw.Body})
}
