package ports

import (
	"context"
	"uuid"

	"wspr/internal/seal"
	"wspr/models"
)

type SecretRepo interface {
	List(ctx context.Context, environmentID uuid.UUID) ([]models.StoredSecret, error)
	Set(ctx context.Context, environmentID uuid.UUID, secrets map[string]seal.Sealed) error
	// Delete fails when any of the names isn't there.
	Delete(ctx context.Context, environmentID uuid.UUID, names []string) error
	// OtherRootKeyIDs is the root keys, besides this one, that something
	// stored is still encrypted with.
	OtherRootKeyIDs(ctx context.Context, rootKeyID string) ([]string, error)
}
