package ports

import (
	"context"
	"payssage/models"
	"uuid"
)

type WalletKeyRepo interface {
	Create(ctx context.Context, toCreate models.WalletKey) (*models.WalletKey, error)
	List(ctx context.Context, walletID uuid.UUID) ([]models.WalletKey, error)
	// GetActive finds the unrevoked key with this prefix. The caller still
	// has to check the whole key against its hash.
	GetActive(ctx context.Context, prefix string) (*models.WalletKey, error)
	SetRefunds(ctx context.Context, walletID, id uuid.UUID, allowed bool) (*models.WalletKey, error)
	Revoke(ctx context.Context, walletID, id uuid.UUID) (*models.WalletKey, error)
	// Touch records that the key was used.
	Touch(ctx context.Context, id uuid.UUID) error
}
