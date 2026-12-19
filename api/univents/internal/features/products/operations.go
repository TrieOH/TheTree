// Package products is the products feature: its repo, handlers and
// operations. Build wires it.
package products

import (
	"context"
	"encoding/json"
	"univents/errs"
	"univents/internal/authz"
	"univents/internal/cachetags"
	"univents/models"
	"univents/ports"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpcache"
)

type Deps struct {
	Events   ports.EventRepo
	Editions ports.EditionRepo
	Products ports.ProductRepo
	Authz    *authz.Service
	// Tx opens the transactions multi-step writes run in; threaded
	// from boot, no package-level runner.
	Tx database.TxRunner
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) CreateInitial(ctx context.Context, payload models.CreateInitialProductInput) (*models.Product, error) {
	edition, err := o.Editions.GetByID(ctx, payload.EditionID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	var product *models.Product
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		p, err := o.Products.CreateProduct(ctx, &models.Product{
			EditionID:            payload.EditionID,
			VendorCode:           payload.VendorCode,
			RequiresRegistration: payload.RequiresRegistration,
		})
		if err != nil {
			return err
		}

		_, err = o.Products.CreateVariant(ctx, &models.ProductVariant{
			EditionID:   payload.EditionID,
			ProductID:   p.ID,
			VendorCode:  payload.VariantVendorCode,
			Name:        payload.Name,
			Description: payload.Description,
			Price:       payload.Price,
			Stock:       payload.Stock,
		})
		if err != nil {
			return err
		}

		product = p
		return nil
	})
	if err != nil {
		return nil, err
	}

	return product, nil
}

func (o *Operations) CreateProductVariant(ctx context.Context, payload models.CreateProductVariantInput) (*models.ProductVariant, error) {
	product, err := o.Products.GetProductByID(ctx, payload.ProductID)
	if err != nil {
		return nil, err
	}

	edition, err := o.Editions.GetByID(ctx, product.EditionID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	variant := &models.ProductVariant{
		EditionID:   product.EditionID,
		ProductID:   product.ID,
		VendorCode:  payload.VendorCode,
		Name:        payload.Name,
		Description: payload.Description,
		Price:       payload.Price,
		Stock:       payload.Stock,
	}

	created, err := o.Products.CreateVariant(ctx, variant)
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.Product(created.ProductID), cachetags.EditionProducts(created.EditionID))
	return created, nil
}

// deleteProduct deletes the product and returns it as it was.
func (o *Operations) deleteProduct(ctx context.Context, id uuid.UUID) (*models.Product, error) {
	existing, err := o.Products.GetProductByID(ctx, id)
	if err != nil {
		return nil, err
	}

	edition, err := o.Editions.GetByID(ctx, existing.EditionID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	err = o.Products.DeleteProduct(ctx, id)
	if err != nil {
		return nil, err
	}
	return existing, nil
}

func (o *Operations) DeleteProductVariant(ctx context.Context, variantID uuid.UUID) error {
	existing, err := o.Products.GetVariantByID(ctx, variantID)
	if err != nil {
		return err
	}

	edition, err := o.Editions.GetByID(ctx, existing.EditionID)
	if err != nil {
		return err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}

	err = o.Products.DeleteVariant(ctx, variantID)
	if err != nil {
		return err
	}
	httpcache.Purge(ctx, cachetags.Variant(existing.ID), cachetags.Product(existing.ProductID), cachetags.EditionProducts(existing.EditionID))
	return nil
}

func (o *Operations) GetProduct(ctx context.Context, productID uuid.UUID) (*models.Product, error) {
	product, err := o.Products.GetProductByID(ctx, productID)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.Product(product.ID), cachetags.EditionProducts(product.EditionID))
	return product, nil
}

func (o *Operations) GetProductByVendorCode(ctx context.Context, editionID uuid.UUID, vendorCode string) (*models.Product, error) {
	product, err := o.Products.GetProductByVendorCode(ctx, editionID, vendorCode)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.Product(product.ID), cachetags.EditionProducts(editionID))
	return product, nil
}

func (o *Operations) GetVariantByVendorCode(ctx context.Context, editionID uuid.UUID, vendorCode string) (*models.ProductVariant, error) {
	variant, err := o.Products.GetVariantByVendorCode(ctx, editionID, vendorCode)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.Variant(variant.ID), cachetags.Product(variant.ProductID), cachetags.EditionProducts(editionID))
	return variant, nil
}

func (o *Operations) ListProductsByEdition(ctx context.Context, editionID uuid.UUID) ([]models.Product, error) {
	return o.Products.ListProductsByEdition(ctx, editionID)
}

func (o *Operations) ListProductVariants(ctx context.Context, productID uuid.UUID) ([]models.ProductVariant, error) {
	variants, err := o.Products.ListVariantsByProduct(ctx, productID)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.Product(productID))
	return variants, nil
}

func (o *Operations) patchProduct(ctx context.Context, payload models.PatchProductInput) (*models.Product, error) {
	existing, err := o.Products.GetProductByID(ctx, payload.ProductID)
	if err != nil {
		return nil, err
	}

	edition, err := o.Editions.GetByID(ctx, existing.EditionID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	product := &models.Product{
		VendorCode:           payload.VendorCode,
		RequiresRegistration: payload.RequiresRegistration,
	}

	return o.Products.PatchProduct(ctx, payload.ProductID, product)
}

func (o *Operations) PatchVariant(ctx context.Context, payload models.PatchProductVariantInput) (*models.ProductVariant, error) {
	existing, err := o.Products.GetVariantByID(ctx, payload.VariantID)
	if err != nil {
		return nil, err
	}

	edition, err := o.Editions.GetByID(ctx, existing.EditionID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	variant := &models.ProductVariant{
		VendorCode:  payload.VendorCode,
		Name:        payload.Name,
		Description: payload.Description,
		Price:       payload.Price,
		Stock:       payload.Stock,
		GalleryURLs: payload.GalleryURLs,
	}

	return o.Products.PatchVariant(ctx, existing.ID, variant)
}

// CreateInitialProduct is the createInitialProduct route: it defaults
// requires_registration to false, creates the product through CreateInitial,
// then purges the edition's products.
func (o *Operations) CreateInitialProduct(ctx context.Context, req models.CreateInitialProductRequest) (*models.Product, error) {
	requiresRegistration := false
	if req.RequiresRegistration != nil {
		requiresRegistration = *req.RequiresRegistration
	}
	product, err := o.CreateInitial(ctx, models.CreateInitialProductInput{
		EditionID:            req.EditionID,
		RequiresRegistration: requiresRegistration,
		VendorCode:           req.VendorCode,
		VariantVendorCode:    req.VariantVendorCode,
		Name:                 req.Name,
		Description:          req.Description,
		Price:                req.Price,
		Stock:                req.Stock,
	})
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.EditionProducts(product.EditionID))
	return product, nil
}

// DeleteProduct is the deleteProduct route: deleteProduct, then a purge of the
// product and the edition's products.
func (o *Operations) DeleteProduct(ctx context.Context, productID uuid.UUID) error {
	product, err := o.deleteProduct(ctx, productID)
	if err != nil {
		return err
	}
	httpcache.Purge(ctx, cachetags.Product(product.ID), cachetags.EditionProducts(product.EditionID))
	return nil
}

// ListEditionProducts is the listEditionProducts route: ListProductsByEdition,
// tagged with the edition's products.
func (o *Operations) ListEditionProducts(ctx context.Context, editionID uuid.UUID) ([]models.Product, error) {
	products, err := o.ListProductsByEdition(ctx, editionID)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.EditionProducts(editionID))
	return products, nil
}

// PatchProduct is the patchProduct route: patchProduct, then a purge of the
// product and the edition's products.
func (o *Operations) PatchProduct(ctx context.Context, payload models.PatchProductInput) (*models.Product, error) {
	product, err := o.patchProduct(ctx, payload)
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.Product(product.ID), cachetags.EditionProducts(product.EditionID))
	return product, nil
}

// PatchProductVariant is the patchProductVariant route: it encodes the gallery
// URLs, patches the variant through PatchVariant, and purges its cached reads.
func (o *Operations) PatchProductVariant(ctx context.Context, req models.PatchProductVariantRequest) (*models.ProductVariant, error) {
	gallery, err := json.Marshal(req.GalleryURLs)
	if err != nil {
		return nil, errs.ErrInvalidGalleryURLs
	}
	variant, err := o.PatchVariant(ctx, models.PatchProductVariantInput{
		VariantID:   req.VariantID,
		VendorCode:  req.VendorCode,
		Name:        req.Name,
		Description: req.Description,
		Price:       req.Price,
		Stock:       req.Stock,
		GalleryURLs: gallery,
	})
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.Variant(variant.ID), cachetags.Product(variant.ProductID), cachetags.EditionProducts(variant.EditionID))
	return variant, nil
}
