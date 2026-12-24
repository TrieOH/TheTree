package ports

import (
	"context"
	"payssage/models"
)

type OAuthStateRepo interface {
	Create(ctx context.Context, state models.OAuthState) (*models.OAuthState, error)
	// Take reads a state and ends it, so it works once.
	Take(ctx context.Context, state string) (*models.OAuthState, error)
	DeleteExpired(ctx context.Context) error
}
