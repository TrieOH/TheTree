package ports

import (
	"context"
	"payssage/models"
	"time"
	"uuid"
)

// DeletionRepo is about one wallet, or an organization with all its wallets:
// the other ID is nil.
type DeletionRepo interface {
	// Lock keeps new payments out until the transaction ends.
	Lock(ctx context.Context, walletID, orgID *uuid.UUID) error
	Count(ctx context.Context, walletID, orgID *uuid.UUID) (*models.Deletion, error)
	// SetDeleted takes nil to restore.
	SetDeleted(ctx context.Context, walletID, orgID *uuid.UUID, at *time.Time) error
	ListExpired(ctx context.Context) (wallets, orgs []uuid.UUID, err error)
	Erase(ctx context.Context, walletID, orgID *uuid.UUID) error
}
