package ports

import (
	"context"
	"payssage/models"
	"uuid"
)

type SellerRepo interface {
	Create(ctx context.Context, toCreate models.Seller) (*models.Seller, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Seller, error)
	List(ctx context.Context) ([]models.Seller, error)
	ListByWallet(ctx context.Context, walletID uuid.UUID) ([]models.Seller, error)
	Revoke(ctx context.Context, id uuid.UUID) error
	// ReplaceCredentials saves refreshed credentials only while the stored
	// refresh token is still oldRefreshToken; it reports whether it did.
	ReplaceCredentials(ctx context.Context, id uuid.UUID, oldRefreshToken string, credentials []byte) (bool, error)
}
