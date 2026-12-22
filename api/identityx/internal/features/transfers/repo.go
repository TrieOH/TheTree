package transfers

import (
	"context"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"IdentityX/ports"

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

// db is the queries handle, on the context's transaction when it carries one.
func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func mapTransfer(src sqlc.GetOwnershipTransferRow) models.OwnershipTransfer {
	return models.OwnershipTransfer{
		ID:               src.ID,
		ProjectID:        src.ProjectID,
		OrganizationID:   src.OrganizationID,
		ToOrganizationID: src.ToOrganizationID,
		Name:             src.Name,
		LogoURL:          src.LogoUrl,
		FromOwnerID:      src.FromOwnerID,
		ToOwnerID:        src.ToOwnerID,
		Status:           models.TransferStatus(src.Status),
		ExpiresAt:        src.ExpiresAt,
		CreatedAt:        src.CreatedAt,
		RespondedAt:      src.RespondedAt,
	}
}

func (repo *Repo) Create(ctx context.Context, in ports.NewTransfer) (*models.OwnershipTransfer, error) {
	id, err := repo.db(ctx).CreateOwnershipTransfer(ctx, sqlc.CreateOwnershipTransferParams{
		ProjectID: in.ProjectID, OrganizationID: in.OrganizationID, ToOrganizationID: in.ToOrganizationID,
		FromOwnerID: in.FromOwnerID, ToOwnerID: in.ToOwnerID, ExpiresAt: in.ExpiresAt,
	})
	if err != nil {
		return nil, repo.dbe(err)
	}
	return repo.GetByID(ctx, id)
}

func (repo *Repo) GetByID(ctx context.Context, id uuid.UUID) (*models.OwnershipTransfer, error) {
	row, err := repo.db(ctx).GetOwnershipTransfer(ctx, id)
	return database.One(row, err, repo.dbe, mapTransfer)
}

func (repo *Repo) GetPending(ctx context.Context, projectID, organizationID *uuid.UUID) (*models.OwnershipTransfer, error) {
	row, err := repo.db(ctx).GetPendingTransferOf(ctx, sqlc.GetPendingTransferOfParams{ProjectID: projectID, OrganizationID: organizationID})
	return database.One(sqlc.GetOwnershipTransferRow(row), err, repo.dbe, mapTransfer)
}

func (repo *Repo) ListPendingTo(ctx context.Context, ownerID uuid.UUID) ([]models.OwnershipTransfer, error) {
	rows, err := repo.db(ctx).ListPendingTransfersToOwner(ctx, ownerID)
	return database.Many(rows, err, repo.dbe, func(src sqlc.ListPendingTransfersToOwnerRow) models.OwnershipTransfer {
		return mapTransfer(sqlc.GetOwnershipTransferRow(src))
	})
}

func (repo *Repo) Close(ctx context.Context, id uuid.UUID, status models.TransferStatus) (bool, error) {
	n, err := repo.db(ctx).CloseOwnershipTransfer(ctx, sqlc.CloseOwnershipTransferParams{ID: id, Status: string(status)})
	return n > 0, repo.dbe(err)
}

func (repo *Repo) CancelOf(ctx context.Context, projectID, organizationID *uuid.UUID) ([]uuid.UUID, error) {
	ids, err := repo.db(ctx).CancelTransfersOf(ctx, sqlc.CancelTransfersOfParams{ProjectID: projectID, OrganizationID: organizationID})
	return ids, repo.dbe(err)
}

func (repo *Repo) CancelOfBanned(ctx context.Context, actorID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := repo.db(ctx).CancelTransfersOfBanned(ctx, actorID)
	return ids, repo.dbe(err)
}

func (repo *Repo) Expire(ctx context.Context) ([]uuid.UUID, error) {
	ids, err := repo.db(ctx).ExpireOwnershipTransfers(ctx)
	return ids, repo.dbe(err)
}
