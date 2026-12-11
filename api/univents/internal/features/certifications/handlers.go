package certifications

import (
	"context"
	"encoding/json"

	idx "sdk/identityx"
	"univents/errs"
	"univents/internal/openapi"
	"univents/models"
)

type Handlers struct {
	ops *Operations
}

func NewHandlers(ops *Operations) *Handlers { return &Handlers{ops: ops} }

func (h *Handlers) CreateCertificationTemplate(ctx context.Context, req openapi.CreateCertificationTemplateRequestObject) (openapi.CreateCertificationTemplateResponseObject, error) {
	design, err := json.Marshal(req.Body.DesignData)
	if err != nil {
		return nil, errs.ErrInvalidDesignData
	}
	template, err := h.ops.CreateTemplate(ctx, models.CreateCertificationTemplateInput{
		EditionID:   req.EditionId,
		Kind:        req.Body.Kind,
		Name:        req.Body.Name,
		Description: req.Body.Description,
		DesignData:  design,
	})
	if err != nil {
		return nil, err
	}
	return openapi.CreateCertificationTemplate201JSONResponse(*template), nil
}

func (h *Handlers) EmitProgramCertifications(ctx context.Context, req openapi.EmitProgramCertificationsRequestObject) (openapi.EmitProgramCertificationsResponseObject, error) {
	err := h.ops.EmitCertsForProgram(ctx, req.ProgramId)
	if err != nil {
		return nil, err
	}
	return openapi.EmitProgramCertifications200JSONResponse(openapi.ProgramCertEmissionResult{ProgramId: req.ProgramId, Queued: true}), nil
}

func (h *Handlers) ListMyCertifications(ctx context.Context, _ openapi.ListMyCertificationsRequestObject) (openapi.ListMyCertificationsResponseObject, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	certs, err := h.ops.ListCertsByUser(ctx, ident.Sub.ID)
	if err != nil {
		return nil, err
	}
	return openapi.ListMyCertifications200JSONResponse{Items: certs}, nil
}

func (h *Handlers) UpdateCertificationTemplate(ctx context.Context, req openapi.UpdateCertificationTemplateRequestObject) (openapi.UpdateCertificationTemplateResponseObject, error) {
	design, err := json.Marshal(req.Body.DesignData)
	if err != nil {
		return nil, errs.ErrInvalidDesignData
	}
	template, err := h.ops.UpdateTemplate(ctx, models.UpdateCertificationTemplateInput{
		TemplateID:  req.TemplateId,
		Kind:        req.Body.Kind,
		Name:        req.Body.Name,
		Description: req.Body.Description,
		DesignData:  design,
	})
	if err != nil {
		return nil, err
	}
	return openapi.UpdateCertificationTemplate200JSONResponse(*template), nil
}

func (h *Handlers) VerifyCertification(ctx context.Context, req openapi.VerifyCertificationRequestObject) (openapi.VerifyCertificationResponseObject, error) {
	cert, err := h.ops.GetCertByHash(ctx, req.Hash)
	if err != nil {
		return nil, err
	}
	resp := models.VerifyCertResponse{
		Valid:      cert.Valid,
		TemplateID: cert.TemplateID,
		Cert:       cert,
	}
	return openapi.VerifyCertification200JSONResponse(resp), nil
}
