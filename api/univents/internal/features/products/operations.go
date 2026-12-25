package products

import (
	"context"
	"encoding/json"
	"univents/errs"
	"univents/internal/authz"
	"univents/internal/cachetags"
	"univents/internal/sqlc"
	"univents/models"
	"uuid"

	"github.com/TrieOH/ts/kit/httpcache"
)

type Deps struct {
	DB    *sqlc.DB
	Authz *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// CreateInitialProduct creates a product with its first variant.
func (o *Operations) CreateInitialProduct(ctx context.Context, payload models.CreateInitialProductInput) (*models.Product, error) {
	_, err := o.Authz.Edition(ctx, payload.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	var product *models.Product
	err = o.DB.WithTx(ctx, func(ctx context.Context) error {
		var err error
		product, err = o.DB.CreateProduct(ctx, sqlc.CreateProductParams{
			EditionID:            payload.EditionID,
			VendorCode:           string(payload.VendorCode),
			RequiresRegistration: payload.RequiresRegistration != nil && *payload.RequiresRegistration,
		})
		if err != nil {
			return err
		}
		_, err = o.DB.CreateProductVariant(ctx, sqlc.CreateProductVariantParams{
			EditionID:   payload.EditionID,
			ProductID:   product.ID,
			VendorCode:  string(payload.VariantVendorCode),
			Name:        payload.Name,
			Description: payload.Description,
			Price:       int64(payload.Price),
			Stock:       payload.Stock,
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return product, nil
}

func (o *Operations) CreateProductVariant(ctx context.Context, payload models.CreateProductVariantInput) (*models.ProductVariant, error) {
	product, err := o.DB.GetProductByID(ctx, payload.ProductID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Edition(ctx, product.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.CreateProductVariant(ctx, sqlc.CreateProductVariantParams{
		EditionID:   product.EditionID,
		ProductID:   product.ID,
		VendorCode:  string(payload.VendorCode),
		Name:        payload.Name,
		Description: payload.Description,
		Price:       int64(payload.Price),
		Stock:       payload.Stock,
	})
}

func (o *Operations) DeleteProduct(ctx context.Context, productID uuid.UUID) error {
	existing, err := o.DB.GetProductByID(ctx, productID)
	if err != nil {
		return err
	}
	_, err = o.Authz.Edition(ctx, existing.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}
	err = o.DB.DeleteProduct(ctx, productID)
	if err != nil {
		return err
	}
	httpcache.Purge(ctx, cachetags.Product(productID), cachetags.EditionProducts(existing.EditionID))
	return nil
}

func (o *Operations) DeleteProductVariant(ctx context.Context, variantID uuid.UUID) error {
	existing, err := o.DB.GetProductVariantByID(ctx, variantID)
	if err != nil {
		return err
	}
	_, err = o.Authz.Edition(ctx, existing.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}
	err = o.DB.DeleteProductVariant(ctx, variantID)
	if err != nil {
		return err
	}
	httpcache.Purge(ctx, cachetags.Variant(existing.ID), cachetags.Product(existing.ProductID), cachetags.EditionProducts(existing.EditionID))
	return nil
}

func (o *Operations) GetProduct(ctx context.Context, productID uuid.UUID) (*models.Product, error) {
	return o.DB.GetProductByID(ctx, productID)
}

func (o *Operations) GetProductByVendorCode(ctx context.Context, editionID uuid.UUID, vendorCode string) (*models.Product, error) {
	return o.DB.GetProductByVendorCode(ctx, sqlc.GetProductByVendorCodeParams{EditionID: editionID, VendorCode: vendorCode})
}

func (o *Operations) GetVariantByVendorCode(ctx context.Context, editionID uuid.UUID, vendorCode string) (*models.ProductVariant, error) {
	return o.DB.GetProductVariantByVendorCode(ctx, sqlc.GetProductVariantByVendorCodeParams{EditionID: editionID, VendorCode: vendorCode})
}

func (o *Operations) ListEditionProducts(ctx context.Context, editionID uuid.UUID) ([]models.Product, error) {
	return o.DB.ListProductsByEdition(ctx, editionID)
}

func (o *Operations) ListProductVariants(ctx context.Context, productID uuid.UUID) ([]models.ProductVariant, error) {
	return o.DB.ListProductVariantsByProduct(ctx, productID)
}

func (o *Operations) PatchProduct(ctx context.Context, payload models.PatchProductInput) (*models.Product, error) {
	existing, err := o.DB.GetProductByID(ctx, payload.ProductID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Edition(ctx, existing.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.PatchProduct(ctx, sqlc.PatchProductParams{
		VendorCode:           (*string)(payload.VendorCode),
		RequiresRegistration: payload.RequiresRegistration,
		ID:                   payload.ProductID,
	})
}

// PatchProductVariant updates the variant. An optional field the payload
// leaves out keeps its value, and one sent as null is cleared.
func (o *Operations) PatchProductVariant(ctx context.Context, payload models.PatchProductVariantInput) (*models.ProductVariant, error) {
	existing, err := o.DB.GetProductVariantByID(ctx, payload.VariantID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Edition(ctx, existing.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	gallery := existing.GalleryURLs
	if payload.GalleryURLs != nil {
		gallery, err = json.Marshal(payload.GalleryURLs)
		if err != nil {
			return nil, errs.ErrInvalidGalleryURLs
		}
	}
	return o.DB.PatchProductVariant(ctx, sqlc.PatchProductVariantParams{
		ID:         payload.VariantID,
		VendorCode: (*string)(payload.VendorCode), Name: payload.Name, Price: (*int64)(payload.Price), GalleryUrls: gallery,
		SetDescription: payload.Description.Set, Description: payload.Description.Value,
		SetStock: payload.Stock.Set, Stock: payload.Stock.Value,
	})
}
