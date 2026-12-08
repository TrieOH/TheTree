package api_keys

import (
	"context"

	"IdentityX/internal/openapi"
	"IdentityX/models"
)

type Handlers struct {
	ops *Operations
}

func NewHandlers(ops *Operations) *Handlers { return &Handlers{ops: ops} }

func deref(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func (h *Handlers) CreateAPIKey(ctx context.Context, req openapi.CreateAPIKeyRequestObject) (openapi.CreateAPIKeyResponseObject, error) {
	key, raw, err := h.ops.Create(ctx, models.CreateAPIKeyInput{
		SubjectID: req.Body.SubjectId,
		Name:      deref(req.Body.Name),
		Env:       deref(req.Body.Env),
		ExpiresAt: req.Body.ExpiresAt,
		ProjectID: &req.ProjectId,
	})
	if err != nil {
		return nil, err
	}
	resp := models.CreateAPIKeyResponse{Key: key, RawKey: raw}
	return openapi.CreateAPIKey201JSONResponse(resp), nil
}
