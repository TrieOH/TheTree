package ports

import (
	"context"
	"univents/models"
	"uuid"
)

// ProductPurchaseRepo is the product_purchases write side: created pending
// at checkout (split 7) as a purchase_items materialization, flipped by the
// webhook receiver (split 4) and the expiry worker (split 7). Method names
// mirror the products repo (satisfied by *products.Repo).
type ProductPurchaseRepo interface {
	CreateProductPurchase(ctx context.Context, toCreate *models.ProductPurchase) (*models.ProductPurchase, error)
	CreateProductPurchases(ctx context.Context, editionID, purchaserID uuid.UUID, registrationID *uuid.UUID, status models.ProductPurchaseStatus, items []models.ProductPurchase) ([]models.ProductPurchase, error)
	UpdateProductPurchaseStatus(ctx context.Context, id uuid.UUID, status models.ProductPurchaseStatus, reason *string) (*models.ProductPurchase, error)
	UpdateProductPurchaseStatuses(ctx context.Context, ids []uuid.UUID, status models.ProductPurchaseStatus, reason *string) ([]models.ProductPurchase, error)
}
