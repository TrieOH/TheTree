package transfers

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

var _ ports.TransferRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{q: q, dbe: database.NewErrorHandler(errs.ErrTransferNotFound)}
}

func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func mapTransfer(src sqlc.Transfer, name string) models.Transfer {
	return models.Transfer{
		ID: src.ID, OrganizationID: src.OrganizationID, WalletID: src.WalletID, Name: name,
		ToActorID: src.ToActorID, ToOrganizationID: src.ToOrganizationID, OfferedBy: src.OfferedBy,
		Status: src.Status, ExpiresAt: src.ExpiresAt, CreatedAt: src.CreatedAt,
	}
}

func (repo *Repo) Create(ctx context.Context, t models.Transfer) (*models.Transfer, error) {
	err := repo.db(ctx).ExpireTransfers(ctx)
	if err != nil {
		return nil, repo.dbe(err)
	}
	row, err := repo.db(ctx).CreateTransfer(ctx, sqlc.CreateTransferParams{
		OrganizationID: t.OrganizationID, WalletID: t.WalletID, ToActorID: t.ToActorID, ToOrganizationID: t.ToOrganizationID,
		OfferedBy: t.OfferedBy, ExpiresAt: t.ExpiresAt,
	})
	return database.One(row, err, repo.dbe, func(src sqlc.Transfer) models.Transfer { return mapTransfer(src, t.Name) })
}

func (repo *Repo) ListOpen(ctx context.Context, actorID uuid.UUID) ([]models.Transfer, error) {
	rows, err := repo.db(ctx).ListTransfers(ctx, &actorID)
	return database.Many(rows, err, repo.dbe, func(src sqlc.ListTransfersRow) models.Transfer { return mapTransfer(src.Transfer, src.Name) })
}

func (repo *Repo) GetOpen(ctx context.Context, id uuid.UUID) (*models.Transfer, error) {
	row, err := repo.db(ctx).GetOpenTransfer(ctx, id)
	return database.One(row, err, repo.dbe, func(src sqlc.GetOpenTransferRow) models.Transfer { return mapTransfer(src.Transfer, src.Name) })
}

func (repo *Repo) Answer(ctx context.Context, id uuid.UUID, status string) error {
	_, err := repo.db(ctx).AnswerTransfer(ctx, sqlc.AnswerTransferParams{ID: id, Status: status})
	return repo.dbe(err)
}
