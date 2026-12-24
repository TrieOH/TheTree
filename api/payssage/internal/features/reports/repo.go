package reports

import (
	"context"
	"payssage/internal/features/intents"
	"payssage/internal/sqlc"
	"payssage/models"
	"payssage/ports"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.ReportRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{q: q, dbe: database.NewErrorHandler(database.ErrNotFound)}
}

func (repo *Repo) Payments(ctx context.Context, walletID, after uuid.UUID, limit int) ([]models.Intent, error) {
	rows, err := repo.q.ExportPayments(ctx, sqlc.ExportPaymentsParams{WalletID: walletID, After: after, MaxRows: limit})
	return database.Many(rows, err, repo.dbe, intents.FromRow)
}
