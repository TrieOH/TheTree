package ports

import (
	"context"
	"payssage/models"
	"uuid"
)

type CollectorRepo interface {
	Create(ctx context.Context, toCreate models.Collector) (*models.Collector, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Collector, error)
	// GetEnabled is the wallet's collector for new payments.
	GetEnabled(ctx context.Context, walletID uuid.UUID) (*models.Collector, error)
	ListByWallet(ctx context.Context, walletID uuid.UUID) ([]models.Collector, error)
	Update(ctx context.Context, toUpdate models.Collector) (*models.Collector, error)
	// Enable turns one on and the wallet's others off. It needs a transaction.
	Enable(ctx context.Context, collector models.Collector) (*models.Collector, error)
	// Adopt gives the collector every real seller connection and payment that
	// has none.
	Adopt(ctx context.Context, collectorID uuid.UUID) error
}
