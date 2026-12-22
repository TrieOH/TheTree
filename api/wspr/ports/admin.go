package ports

import (
	"context"
	"time"

	"wspr/models"
)

// AdminRepo stores the super admin and their sessions. Sessions are found by
// their token's hash; the token itself is never stored.
type AdminRepo interface {
	Create(ctx context.Context, handle, email, passwordHash string) (*models.Admin, error)
	Get(ctx context.Context) (*models.Admin, error)
	SetPassword(ctx context.Context, passwordHash string) error
	CreateSession(ctx context.Context, tokenHash []byte, expiresAt time.Time) error
	GetBySession(ctx context.Context, tokenHash []byte) (*models.Admin, error)
	DeleteSession(ctx context.Context, tokenHash []byte) error
	DeleteSessions(ctx context.Context) error
	DeleteExpiredSessions(ctx context.Context) error
}
