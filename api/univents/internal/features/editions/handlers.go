package editions

import (
	"context"

	"lib/httpcache"
	"univents/internal/cachetags"
	"univents/internal/openapi"
	"univents/models"
)

type Handlers struct {
	ops *Operations
}

func NewHandlers(ops *Operations) *Handlers { return &Handlers{ops: ops} }

func (h *Handlers) PatchEdition(ctx context.Context, req openapi.PatchEditionRequestObject) (openapi.PatchEditionResponseObject, error) {
	edition, err := h.ops.Patch(ctx, models.PatchEditionInput{
		EditionID:           req.EditionId,
		Name:                req.Body.Name,
		Slug:                req.Body.Slug,
		Tagline:             req.Body.Tagline,
		Description:         req.Body.Description,
		RegistrationOpensAt: req.Body.RegistrationOpensAt,
		StartsAt:            req.Body.StartsAt,
		EndsAt:              req.Body.EndsAt,
		LocationName:        req.Body.LocationName,
		LocationAddress:     req.Body.LocationDescription,
		LogoURL:             req.Body.LogoUrl,
		BannerURL:           req.Body.BannerUrl,
		ContactEmail:        req.Body.ContactEmail,
	})
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.EventEditions(edition.EventID))
	return openapi.PatchEdition200JSONResponse(*edition), nil
}
