package ports

import (
	"context"
	"univents/models"
	"uuid"
)

type PurchaseRepo interface {
	CreatePurchase(ctx context.Context, toCreate *models.Purchase) (*models.Purchase, error)
	CreatePurchaseItem(ctx context.Context, toCreate *models.PurchaseItem) (*models.PurchaseItem, error)
	CreatePurchaseItems(ctx context.Context, purchaseID uuid.UUID, items []models.PurchaseItem) ([]models.PurchaseItem, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Purchase, error)
	GetByIDForOwner(ctx context.Context, id, purchaserID uuid.UUID) (*models.Purchase, error)
	GetByIntentID(ctx context.Context, intentID uuid.UUID) (*models.Purchase, error)
	ListByPurchaser(ctx context.Context, purchaserID uuid.UUID) ([]models.Purchase, error)
	ListByEdition(ctx context.Context, editionID uuid.UUID) ([]models.Purchase, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status models.PurchaseStatus, reason *string) (*models.Purchase, error)
	// UpdateStatusIf transitions status from `from` to `to`, returning
	// (nil, nil) if the current status does not match.
	UpdateStatusIf(ctx context.Context, id uuid.UUID, from, to models.PurchaseStatus, reason *string) (*models.Purchase, error)
	AttachIntent(ctx context.Context, id uuid.UUID, sellerID, intentID uuid.UUID, qrCode, qrCodeBase64 *string) (*models.Purchase, error)
	ListItemsByPurchase(ctx context.Context, purchaseID uuid.UUID) ([]models.PurchaseItem, error)
	ListItemsByPurchases(ctx context.Context, purchaseIDs []uuid.UUID) (map[uuid.UUID][]models.PurchaseItem, error)
	Availability(ctx context.Context, editionID uuid.UUID) ([]models.ItemAvailability, error)
}
