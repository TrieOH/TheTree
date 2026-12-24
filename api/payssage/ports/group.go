package ports

import (
	"context"
	"payssage/models"
	"uuid"
)

type GroupRepo interface {
	// Save creates the group, or changes its label when there is one.
	Save(ctx context.Context, walletID uuid.UUID, group models.GroupRef) error
	Get(ctx context.Context, walletID uuid.UUID, id string) (*models.Group, error)
	List(ctx context.Context, walletID uuid.UUID) ([]models.Group, error)
	Totals(ctx context.Context, walletID uuid.UUID, id string, sandbox bool) ([]models.Totals, error)
}
