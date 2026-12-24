package ports

import (
	"context"
	"payssage/models"
	"uuid"
)

type ReportRepo interface {
	// Payments is a page of a wallet's payments, the oldest first.
	Payments(ctx context.Context, walletID uuid.UUID, filter models.ReportFilter, after uuid.UUID, limit int) ([]models.ExportedPayment, error)
	Sellers(ctx context.Context, walletID uuid.UUID, filter models.ReportFilter) ([]models.SellerReport, error)
}
