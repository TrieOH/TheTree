package ports

import (
	"context"
	"univents/models"
	"uuid"
)

type ProductPurchaseRepo interface {
	CreateProductPurchase(ctx context.Context, toCreate *models.ProductPurchase) (*models.ProductPurchase, error)
	CreateProductPurchases(ctx context.Context, editionID, purchaserID uuid.UUID, registrationID *uuid.UUID, status models.ProductPurchaseStatus, items []models.ProductPurchase) ([]models.ProductPurchase, error)
	UpdateProductPurchaseStatus(ctx context.Context, id uuid.UUID, status models.ProductPurchaseStatus, reason *string) (*models.ProductPurchase, error)
	UpdateProductPurchaseStatuses(ctx context.Context, ids []uuid.UUID, status models.ProductPurchaseStatus, reason *string) ([]models.ProductPurchase, error)
}
