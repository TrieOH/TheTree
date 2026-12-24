package ports

import (
	"context"
	"payssage/models"
	"uuid"
)

type ReportRepo interface {
	// Payments is a page of a wallet's real payments, the oldest first.
	Payments(ctx context.Context, walletID, after uuid.UUID, limit int) ([]models.Intent, error)
}
