package ports

import (
	"context"
	"uuid"

	"wspr/models"
)

type KeyRepo interface {
	Create(ctx context.Context, key models.NewServiceKey) (*models.ServiceKey, error)
	List(ctx context.Context, environmentID uuid.UUID) ([]models.ServiceKey, error)
	// Revoke is for good. Revoking a revoked key changes nothing.
	Revoke(ctx context.Context, environmentID, keyID uuid.UUID) error
	// DeleteRevoked doesn't find a key that still works.
	DeleteRevoked(ctx context.Context, environmentID, keyID uuid.UUID) error
	// FindActive is the ID of the key with this lookup hash, unless it's
	// revoked.
	FindActive(ctx context.Context, lookupHash []byte) (uuid.UUID, error)
	WithSecrets(ctx context.Context, keyID uuid.UUID) (*models.KeyWithSecrets, error)
}
