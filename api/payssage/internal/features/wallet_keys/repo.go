package wallet_keys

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

var _ ports.WalletKeyRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{q: q, dbe: database.NewErrorHandler(errs.ErrWalletKeyNotFound)}
}

func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func mapKey(src sqlc.WalletKey) models.WalletKey { return models.WalletKey(src) }

func (repo *Repo) Create(ctx context.Context, toCreate models.WalletKey) (*models.WalletKey, error) {
	row, err := repo.db(ctx).CreateWalletKey(ctx, sqlc.CreateWalletKeyParams{
		WalletID: toCreate.WalletID, Name: toCreate.Name, Prefix: toCreate.Prefix, Hash: toCreate.Hash,
		CanRefund: toCreate.CanRefund, CreatedBy: toCreate.CreatedBy,
	})
	return database.One(row, err, repo.dbe, mapKey)
}

func (repo *Repo) GetActive(ctx context.Context, prefix string) (*models.WalletKey, error) {
	row, err := repo.db(ctx).GetActiveWalletKey(ctx, prefix)
	return database.One(row, err, repo.dbe, mapKey)
}

func (repo *Repo) List(ctx context.Context, walletID uuid.UUID) ([]models.WalletKey, error) {
	rows, err := repo.db(ctx).ListWalletKeys(ctx, walletID)
	return database.Many(rows, err, repo.dbe, mapKey)
}

func (repo *Repo) Revoke(ctx context.Context, walletID, id uuid.UUID) (*models.WalletKey, error) {
	row, err := repo.db(ctx).RevokeWalletKey(ctx, sqlc.RevokeWalletKeyParams{ID: id, WalletID: walletID})
	return database.One(row, err, repo.dbe, mapKey)
}

func (repo *Repo) SetRefunds(ctx context.Context, walletID, id uuid.UUID, allowed bool) (*models.WalletKey, error) {
	row, err := repo.db(ctx).SetWalletKeyRefunds(ctx, sqlc.SetWalletKeyRefundsParams{ID: id, WalletID: walletID, CanRefund: allowed})
	return database.One(row, err, repo.dbe, mapKey)
}

func (repo *Repo) Touch(ctx context.Context, id uuid.UUID) error {
	return repo.dbe(repo.db(ctx).TouchWalletKey(ctx, id))
}
