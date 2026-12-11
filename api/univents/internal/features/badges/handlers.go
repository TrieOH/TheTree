package badges

import (
	"context"
	"encoding/json"
	"uuid"

	"univents/errs"
	"univents/internal/openapi"
	"univents/models"
)

type Handlers struct {
	ops *Operations
}

func NewHandlers(ops *Operations) *Handlers { return &Handlers{ops: ops} }

func (h *Handlers) CreateBadgeTemplate(ctx context.Context, req openapi.CreateBadgeTemplateRequestObject) (openapi.CreateBadgeTemplateResponseObject, error) {
	design, err := json.Marshal(req.Body.DesignData)
	if err != nil {
		return nil, errs.ErrInvalidDesignData
	}
	template, err := h.ops.CreateTemplate(ctx, models.CreateBadgeTemplateInput{
		EditionID:    req.EditionId,
		TicketTypeID: req.Body.TicketTypeId,
		Origin:       req.Body.Origin,
		Name:         req.Body.Name,
		DesignData:   design,
	})
	if err != nil {
		return nil, err
	}
	return openapi.CreateBadgeTemplate201JSONResponse(*template), nil
}

func (h *Handlers) GetEditionBadgesPrint(ctx context.Context, req openapi.GetEditionBadgesPrintRequestObject) (openapi.GetEditionBadgesPrintResponseObject, error) {
	var emissionIDs []uuid.UUID
	if req.Params.EmissionIds != nil {
		emissionIDs = *req.Params.EmissionIds
	}

	items, err := h.ops.PrintByEdition(ctx, req.EditionId, emissionIDs)
	if err != nil {
		return nil, err
	}
	return openapi.GetEditionBadgesPrint200JSONResponse{Items: items}, nil
}

func (h *Handlers) UpdateBadgeTemplate(ctx context.Context, req openapi.UpdateBadgeTemplateRequestObject) (openapi.UpdateBadgeTemplateResponseObject, error) {
	input := models.UpdateBadgeTemplateInput{TemplateID: req.TemplateId}

	if req.Body.Name != nil {
		name := *req.Body.Name
		input.Name = &name
	}
	if req.Body.DesignData != nil {
		design, err := json.Marshal(req.Body.DesignData)
		if err != nil {
			return nil, err
		}
		input.DesignData = design
	}

	template, err := h.ops.UpdateTemplate(ctx, input)
	if err != nil {
		return nil, err
	}
	return openapi.UpdateBadgeTemplate200JSONResponse(*template), nil
}
