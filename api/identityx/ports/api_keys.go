package ports

import (
	"IdentityX/models"
	"context"
	"uuid"
)

type APIKeysRepo interface {
	Create(ctx context.Context, toCreate models.APIKey) (*models.APIKey, error)
	GetByPrefix(ctx context.Context, prefix string) (*models.APIKey, error)
	GetWithActorByPrefix(ctx context.Context, prefix string) (*models.APIKey, *models.Actor, error)
	ListByProject(ctx context.Context, projectID uuid.UUID) ([]models.APIKey, error)
	RevokeByProject(ctx context.Context, projectID, keyID uuid.UUID) (*models.APIKey, error)
}
