package ports

import (
	"IdentityX/models"
	"context"
	"uuid"
)

type NotificationRepo interface {
	Create(ctx context.Context, n models.Notification) (*models.Notification, error)
	ListForActor(ctx context.Context, actorID uuid.UUID, unreadOnly bool, kind *string, limit, offset int) ([]models.Notification, error)
	CountUnreadForActor(ctx context.Context, actorID uuid.UUID) (int, error)
	MarkRead(ctx context.Context, id, actorID uuid.UUID) (*models.Notification, error)
	MarkAllRead(ctx context.Context, actorID uuid.UUID) error
	// ResolveByReference sets payload.status on matching notifications and marks them read.
	ResolveByReference(ctx context.Context, kind string, referenceID uuid.UUID, status string) error
	ExistsForActorAndReference(ctx context.Context, actorID uuid.UUID, kind string, referenceID uuid.UUID) (bool, error)
}
