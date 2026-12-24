package ports

import (
	"context"
	"payssage/models"
	"uuid"
)

type WebhookEventRepo interface {
	Create(ctx context.Context, toCreate models.WebhookEvent) (*models.WebhookEvent, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.WebhookEvent, error)
	// ListByWallet is a page of them, of one type when there is one.
	ListByWallet(ctx context.Context, walletID uuid.UUID, eventType *string, cursor *uuid.UUID, limit int) ([]models.WebhookEvent, error)
	// DeleteOldMessages empties what providers sent more than 90 days ago, and
	// says how many there were.
	DeleteOldMessages(ctx context.Context, limit int) (int64, error)
	// ListByIntent is all of a payment's, the oldest first.
	ListByIntent(ctx context.Context, intentID uuid.UUID) ([]models.WebhookEvent, error)
}
