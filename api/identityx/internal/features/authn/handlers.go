package authn

import (
	"context"
	"strings"

	"IdentityX/errs"
	"IdentityX/internal/openapi"
	"IdentityX/internal/setup"
	"IdentityX/models"
)

type Handlers struct {
	ops   *Operations
	setup *setup.State
}

func NewHandlers(ops *Operations, st *setup.State) *Handlers {
	return &Handlers{ops: ops, setup: st}
}

func (h *Handlers) GetIntrospect(ctx context.Context, _ openapi.GetIntrospectRequestObject) (openapi.GetIntrospectResponseObject, error) {
	identity, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	return openapi.GetIntrospect200JSONResponse(*identity), nil
}

func (h *Handlers) GetJWKS(ctx context.Context, req openapi.GetJWKSRequestObject) (openapi.GetJWKSResponseObject, error) {
	jwks, err := h.ops.JWKS(ctx, req.Params.ProjectId)
	if err != nil {
		return nil, err
	}
	keys, _ := jwks["keys"].([]map[string]any)
	return openapi.GetJWKS200JSONResponse{Keys: &keys}, nil
}

func (h *Handlers) GetSetup(ctx context.Context, _ openapi.GetSetupRequestObject) (openapi.GetSetupResponseObject, error) {
	done, err := h.setup.Check(ctx)
	if err != nil {
		return nil, err
	}
	if done {
		return nil, errs.ErrSetupComplete
	}
	return openapi.GetSetup204Response{}, nil
}

func (h *Handlers) PostResetPassword(ctx context.Context, req openapi.PostResetPasswordRequestObject) (openapi.PostResetPasswordResponseObject, error) {
	err := h.ops.ResetPassword(ctx, models.ResetPasswordInput{
		Token:       req.Body.Token,
		NewPassword: req.Body.Password,
	})
	if err != nil {
		return nil, err
	}
	return openapi.PostResetPassword204Response{}, nil
}

func (h *Handlers) PostLogout(ctx context.Context, req openapi.PostLogoutRequestObject) (openapi.PostLogoutResponseObject, error) {
	accessToken, found := strings.CutPrefix(req.Params.Authorization, "Bearer ")
	if !found {
		return nil, errs.ErrInvalidAccessToken
	}
	err := h.ops.Logout(ctx, models.LogoutInput{
		AccessToken: accessToken,
	})
	if err != nil {
		return nil, err
	}
	return openapi.PostLogout204Response{}, nil
}

func (h *Handlers) PostRegister(ctx context.Context, req openapi.PostRegisterRequestObject) (openapi.PostRegisterResponseObject, error) {
	err := h.ops.Register(ctx, models.IDXRegisterInput{
		Email:       req.Body.Email,
		Password:    req.Body.Password,
		ProjectID:   req.Params.ProjectId,
		AcceptedTos: req.Body.AcceptedTos != nil && *req.Body.AcceptedTos,
	})
	if err != nil {
		return nil, err
	}
	return openapi.PostRegister201Response{}, nil
}

func (h *Handlers) PostSetup(ctx context.Context, req openapi.PostSetupRequestObject) (openapi.PostSetupResponseObject, error) {
	done, err := h.setup.Check(ctx)
	if err != nil {
		return nil, err
	}
	if done {
		return nil, errs.ErrSetupComplete
	}
	err = h.ops.Setup(ctx, models.SetupInput{
		Email:    req.Body.Email,
		Password: req.Body.Password,
	})
	if err != nil {
		return nil, err
	}
	tokens, err := h.ops.PostLogin(ctx, models.IDXLoginInput{
		Email:    req.Body.Email,
		Password: req.Body.Password,
	})
	if err != nil {
		return nil, err
	}
	h.setup.MarkComplete()
	return openapi.PostSetup201JSONResponse(*tokens), nil
}
