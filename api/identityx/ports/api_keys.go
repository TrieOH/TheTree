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
	// ListPlatform and RevokePlatform cover the platform's own keys: no
	// project, and a service actor as the subject.
	ListPlatform(ctx context.Context) ([]models.APIKey, error)
	RevokePlatform(ctx context.Context, keyID uuid.UUID) (*models.APIKey, error)
}
