package products

import (
	"context"
	"encoding/json"

	"lib/httpcache"
	"univents/errs"
	"univents/internal/cachetags"
	"univents/internal/openapi"
	"univents/models"
)

type Handlers struct {
	ops *Operations
}

func NewHandlers(ops *Operations) *Handlers { return &Handlers{ops: ops} }

func (h *Handlers) CreateInitialProduct(ctx context.Context, req openapi.CreateInitialProductRequestObject) (openapi.CreateInitialProductResponseObject, error) {
	requiresRegistration := false
	if req.Body.RequiresRegistration != nil {
		requiresRegistration = *req.Body.RequiresRegistration
	}
	product, err := h.ops.CreateInitial(ctx, models.CreateInitialProductInput{
		EditionID:            req.EditionId,
		RequiresRegistration: requiresRegistration,
		VendorCode:           req.Body.VendorCode,
		VariantVendorCode:    req.Body.VariantVendorCode,
		Name:                 req.Body.Name,
		Description:          req.Body.Description,
		Price:                req.Body.Price,
		Stock:                req.Body.Stock,
	})
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.EditionProducts(product.EditionID))
	return openapi.CreateInitialProduct201JSONResponse(*product), nil
}

func (h *Handlers) DeleteProduct(ctx context.Context, req openapi.DeleteProductRequestObject) (openapi.DeleteProductResponseObject, error) {
	product, err := h.ops.DeleteProduct(ctx, req.ProductId)
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.EditionProducts(product.EditionID))
	return openapi.DeleteProduct204Response{}, nil
}

func (h *Handlers) ListEditionProducts(ctx context.Context, req openapi.ListEditionProductsRequestObject) (openapi.ListEditionProductsResponseObject, error) {
	products, err := h.ops.ListProductsByEdition(ctx, req.EditionId)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.EditionProducts(req.EditionId))
	return openapi.ListEditionProducts200JSONResponse{Items: products}, nil
}

func (h *Handlers) PatchProduct(ctx context.Context, req openapi.PatchProductRequestObject) (openapi.PatchProductResponseObject, error) {
	product, err := h.ops.PatchProduct(ctx, models.PatchProductInput{
		ProductID:            req.ProductId,
		VendorCode:           req.Body.VendorCode,
		RequiresRegistration: req.Body.RequiresRegistration,
	})
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.EditionProducts(product.EditionID))
	return openapi.PatchProduct200JSONResponse(*product), nil
}

func (h *Handlers) PatchProductVariant(ctx context.Context, req openapi.PatchProductVariantRequestObject) (openapi.PatchProductVariantResponseObject, error) {
	gallery, err := json.Marshal(req.Body.GalleryUrls)
	if err != nil {
		return nil, errs.ErrInvalidGalleryURLs
	}
	variant, err := h.ops.PatchVariant(ctx, models.PatchProductVariantInput{
		VariantID:   req.VariantId,
		VendorCode:  req.Body.VendorCode,
		Name:        req.Body.Name,
		Description: req.Body.Description,
		Price:       req.Body.Price,
		Stock:       req.Body.Stock,
		GalleryURLs: gallery,
	})
	if err != nil {
		return nil, err
	}
	return openapi.PatchProductVariant200JSONResponse(*variant), nil
}
