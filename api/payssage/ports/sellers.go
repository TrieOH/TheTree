package ports

import (
	"context"
	"encoding/json"
	"payssage/models"
	"uuid"
)

type SellerRepo interface {
	Create(ctx context.Context, toCreate models.Seller) (*models.Seller, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Seller, error)
	List(ctx context.Context) ([]models.Seller, error)
	ListByWallet(ctx context.Context, walletID uuid.UUID) ([]models.Seller, error)
	// ListActiveByProviderUserID lists the unrevoked sellers of one provider
	// account, across wallets.
	ListActiveByProviderUserID(ctx context.Context, provider, providerUserID string) ([]models.Seller, error)
	Revoke(ctx context.Context, id uuid.UUID) error
	// ReplaceCredentials saves new credentials only while the stored ones are
	// still old; it reports whether it did.
	ReplaceCredentials(ctx context.Context, id uuid.UUID, old, credentials json.RawMessage) (bool, error)
	// ListPlain lists the sellers whose tokens aren't encrypted yet.
	ListPlain(ctx context.Context) ([]models.Seller, error)
}
