package groups

import (
	"context"
	"payssage/errs"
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

var _ ports.GroupRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{q: q, dbe: database.NewErrorHandler(errs.ErrGroupNotFound)}
}

func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func mapGroup(src sqlc.Group) models.Group {
	return models.Group{WalletID: src.WalletID, ID: src.ID, Label: src.Label, CreatedAt: src.CreatedAt}
}

func (repo *Repo) Save(ctx context.Context, walletID uuid.UUID, group models.GroupRef) error {
	return repo.dbe(repo.db(ctx).SaveGroup(ctx, sqlc.SaveGroupParams{WalletID: walletID, ID: group.ID, Label: group.Label}))
}

func (repo *Repo) Get(ctx context.Context, walletID uuid.UUID, id string) (*models.Group, error) {
	row, err := repo.db(ctx).GetGroup(ctx, sqlc.GetGroupParams{WalletID: walletID, ID: id})
	return database.One(row, err, repo.dbe, mapGroup)
}

func (repo *Repo) List(ctx context.Context, walletID uuid.UUID) ([]models.Group, error) {
	rows, err := repo.db(ctx).ListGroups(ctx, walletID)
	return database.Many(rows, err, repo.dbe, mapGroup)
}

func (repo *Repo) Totals(ctx context.Context, walletID uuid.UUID, id string, sandbox bool) ([]models.Totals, error) {
	rows, err := repo.db(ctx).GroupTotals(ctx, sqlc.GroupTotalsParams{WalletID: walletID, GroupID: id, Sandbox: sandbox})
	return database.Many(rows, err, repo.dbe, func(src sqlc.GroupTotalsRow) models.Totals { return models.Totals(src) })
}
