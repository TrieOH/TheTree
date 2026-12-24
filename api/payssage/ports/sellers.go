package ports

import (
	"context"
	"encoding/json"
	"payssage/models"
	"uuid"
)

// SellerRepo reads and writes a seller as one app sees it.
type SellerRepo interface {
	// Connect saves a seller's connection, making the seller when ID is zero.
	// It needs a transaction.
	Connect(ctx context.Context, seller models.Seller) (*models.Seller, error)
	GetByID(ctx context.Context, id uuid.UUID, app models.AppKey) (*models.Seller, error)
	ListByWallet(ctx context.Context, walletID uuid.UUID, app models.AppKey) ([]models.Seller, error)
	SetPaused(ctx context.Context, walletID, id uuid.UUID, paused bool) error
	// ListByGroup is the ones who sold in a group.
	ListByGroup(ctx context.Context, walletID uuid.UUID, app models.AppKey, groupID *string) ([]models.Seller, error)
	// FindAccount is the wallet's seller for a provider account, connected or
	// not.
	FindAccount(ctx context.Context, walletID uuid.UUID, app models.AppKey, providerUserID string) (uuid.UUID, error)
	// ListActiveByProviderUserID lists the unrevoked sellers of one provider
	// account, across wallets.
	ListActiveByProviderUserID(ctx context.Context, provider string, app models.AppKey, providerUserID string) ([]models.Seller, error)
	// ListByAccount lists the active connections of one account to one app at
	// the provider, across wallets and collectors. sharedClientID is the app of
	// the connections without a collector.
	ListByAccount(ctx context.Context, app models.ProviderApp, sharedClientID, providerUserID string) ([]models.Seller, error)
	// ListConnections lists a wallet's active connections, to any app.
	ListConnections(ctx context.Context, walletID uuid.UUID) ([]models.Seller, error)
	Revoke(ctx context.Context, id uuid.UUID, app models.AppKey) error
	// ReplaceCredentials saves new credentials only while the stored ones are
	// still old; it reports whether it did.
	ReplaceCredentials(ctx context.Context, id uuid.UUID, app models.AppKey, old, credentials json.RawMessage) (bool, error)
	// ListPlain lists the sellers whose tokens aren't encrypted yet.
	ListPlain(ctx context.Context) ([]models.Seller, error)
}
