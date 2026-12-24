package ports

import (
	"context"
	"payssage/models"
	"uuid"
)

type NotificationRepo interface {
	// Create answers database.ErrNotFound when the person was told already.
	Create(ctx context.Context, toCreate models.Notification) (*models.Notification, error)
	Get(ctx context.Context, id uuid.UUID) (*models.Notification, error)
	List(ctx context.Context, actorID uuid.UUID, unreadOnly bool, cursor *uuid.UUID, limit int) ([]models.Notification, error)
	CountUnread(ctx context.Context, actorID uuid.UUID) (int64, error)
	// Read marks one as read, or all when id is nil, and says how many.
	Read(ctx context.Context, actorID uuid.UUID, id *uuid.UUID) (int64, error)
	// ListWalletNotified is who hears about a wallet.
	ListWalletNotified(ctx context.Context, walletID uuid.UUID) ([]uuid.UUID, error)
	// RefundRate is that of the seller who got the payment.
	RefundRate(ctx context.Context, intentID uuid.UUID) (*models.RefundRate, error)
}
