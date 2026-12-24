package deletion

import (
	"context"
	"payssage/errs"
	"payssage/internal/sqlc"
	"payssage/models"
	"payssage/ports"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.DeletionRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{q: q, dbe: database.NewErrorHandler(errs.ErrNothingToRestore)}
}

func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func (repo *Repo) Lock(ctx context.Context, walletID, orgID *uuid.UUID) error {
	return repo.dbe(repo.db(ctx).LockWallets(ctx, sqlc.LockWalletsParams{WalletID: walletID, OrganizationID: orgID}))
}

func (repo *Repo) Count(ctx context.Context, walletID, orgID *uuid.UUID) (*models.Deletion, error) {
	row, err := repo.db(ctx).CountContents(ctx, sqlc.CountContentsParams{WalletID: walletID, OrganizationID: orgID})
	return database.One(row, err, repo.dbe, func(src sqlc.CountContentsRow) models.Deletion {
		return models.Deletion{
			Wallets: src.Wallets, Payments: src.Payments, Sellers: src.Sellers, OpenPayments: src.OpenPayments, OpenRefunds: src.OpenRefunds,
		}
	})
}

func (repo *Repo) SetDeleted(ctx context.Context, walletID, orgID *uuid.UUID, at *time.Time) error {
	if orgID != nil {
		_, err := repo.db(ctx).SetOrganizationDeleted(ctx, sqlc.SetOrganizationDeletedParams{ID: *orgID, DeletedAt: at})
		return repo.dbe(err)
	}
	_, err := repo.db(ctx).SetWalletDeleted(ctx, sqlc.SetWalletDeletedParams{ID: *walletID, DeletedAt: at})
	return repo.dbe(err)
}

func (repo *Repo) ListExpired(ctx context.Context) (wallets, orgs []uuid.UUID, err error) {
	wallets, err = repo.db(ctx).ListWalletsToErase(ctx)
	if err == nil {
		orgs, err = repo.db(ctx).ListOrganizationsToErase(ctx)
	}
	return wallets, orgs, repo.dbe(err)
}

// Erase needs a transaction. The audit log stays.
func (repo *Repo) Erase(ctx context.Context, walletID, orgID *uuid.UUID) error {
	if orgID != nil {
		err := repo.db(ctx).EraseNotifications(ctx, orgID.String())
		if err == nil {
			err = repo.db(ctx).EraseOrganization(ctx, *orgID)
		}
		return repo.dbe(err)
	}
	err := repo.db(ctx).EraseWalletPayments(ctx, *walletID)
	if err == nil {
		err = repo.db(ctx).EraseNotifications(ctx, walletID.String())
	}
	if err == nil {
		err = repo.db(ctx).EraseWallet(ctx, *walletID)
	}
	return repo.dbe(err)
}
