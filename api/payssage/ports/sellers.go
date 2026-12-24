package ports

import (
	"context"
	"encoding/json"
	"payssage/models"
	"uuid"
)

// SellerRepo reads and writes one side of a seller at a time: its real
// connection, or its sandbox one.
type SellerRepo interface {
	// Connect saves a seller's connection, making the seller when ID is zero.
	// It needs a transaction.
	Connect(ctx context.Context, seller models.Seller) (*models.Seller, error)
	GetByID(ctx context.Context, id uuid.UUID, sandbox bool) (*models.Seller, error)
	ListByWallet(ctx context.Context, walletID uuid.UUID, sandbox bool) ([]models.Seller, error)
	// ListActiveByProviderUserID lists the unrevoked sellers of one provider
	// account, across wallets.
	ListActiveByProviderUserID(ctx context.Context, provider string, sandbox bool, providerUserID string) ([]models.Seller, error)
	Revoke(ctx context.Context, id uuid.UUID, sandbox bool) error
	// ReplaceCredentials saves new credentials only while the stored ones are
	// still old; it reports whether it did.
	ReplaceCredentials(ctx context.Context, id uuid.UUID, sandbox bool, old, credentials json.RawMessage) (bool, error)
	// ListPlain lists the sellers whose tokens aren't encrypted yet.
	ListPlain(ctx context.Context) ([]models.Seller, error)
}
