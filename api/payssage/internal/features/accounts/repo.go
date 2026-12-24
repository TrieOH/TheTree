package accounts

import (
	"context"
	"payssage/internal/sqlc"
	"payssage/ports"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.AccountRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{q: q, dbe: database.NewErrorHandler(database.ErrNotFound)}
}

func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func (repo *Repo) LockWallets(ctx context.Context, actorID uuid.UUID) error {
	return repo.dbe(repo.db(ctx).LockOwnWallets(ctx, actorID))
}

func (repo *Repo) Wallets(ctx context.Context, actorID uuid.UUID) (all, inProgress []string, err error) {
	rows, err := repo.db(ctx).ListOwnWallets(ctx, actorID)
	for _, row := range rows {
		all = append(all, row.Name)
		if row.InProgress {
			inProgress = append(inProgress, row.Name)
		}
	}
	return all, inProgress, repo.dbe(err)
}

func (repo *Repo) Close(ctx context.Context, actorID uuid.UUID, at time.Time, exceptWallet uuid.UUID) error {
	return repo.dbe(repo.db(ctx).CloseAccount(ctx, sqlc.CloseAccountParams{ActorID: actorID, ClosedAt: at, ExceptWallet: exceptWallet}))
}

func (repo *Repo) Reopen(ctx context.Context, actorID uuid.UUID) error {
	return repo.dbe(repo.db(ctx).ReopenAccount(ctx, actorID))
}

func (repo *Repo) IsClosed(ctx context.Context, actorID uuid.UUID) (bool, error) {
	closed, err := repo.db(ctx).IsAccountClosed(ctx, actorID)
	return closed, repo.dbe(err)
}

func (repo *Repo) ListToCheck(ctx context.Context, exceptWallet uuid.UUID) ([]uuid.UUID, error) {
	ids, err := repo.db(ctx).ListAccountsToCheck(ctx, exceptWallet)
	return ids, repo.dbe(err)
}

func (repo *Repo) MarkChecked(ctx context.Context, actorID uuid.UUID) error {
	return repo.dbe(repo.db(ctx).MarkAccountChecked(ctx, actorID))
}

func (repo *Repo) Forget(ctx context.Context) error {
	return repo.dbe(repo.db(ctx).ForgetClosedAccounts(ctx))
}
