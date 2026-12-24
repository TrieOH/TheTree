package ports

import (
	"context"
	"payssage/models"
	"time"
	"uuid"
)

// RefundRepo keeps what was in an order, and what was given back or disputed.
type RefundRepo interface {
	CreateItems(ctx context.Context, intentID uuid.UUID, items []models.Item) error
	ListItems(ctx context.Context, intentID uuid.UUID) ([]models.Item, error)
	// Create needs a transaction: it saves the refund and its items.
	Create(ctx context.Context, refund models.Refund) (*models.Refund, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Refund, error)
	ListByIntent(ctx context.Context, intentID uuid.UUID) ([]models.Refund, error)
	// ListStale lists pending refunds nobody has settled since before.
	ListStale(ctx context.Context, before time.Time, limit int) ([]uuid.UUID, error)
	// SaveDispute answers not found when nothing about the dispute changed.
	SaveDispute(ctx context.Context, dispute models.Dispute) (*models.Dispute, error)
	ListDisputes(ctx context.Context, intentID uuid.UUID) ([]models.Dispute, error)
	ListByWallet(ctx context.Context, walletID uuid.UUID, filter models.MoneyBackFilter, limit int) ([]models.Refund, error)
	ListDisputesByWallet(ctx context.Context, walletID uuid.UUID, filter models.MoneyBackFilter, limit int) ([]models.Dispute, error)
	Succeed(ctx context.Context, id uuid.UUID, confirmed models.ProviderRefund) (*models.Refund, error)
	Fail(ctx context.Context, id uuid.UUID, failure string) (*models.Refund, error)
}
