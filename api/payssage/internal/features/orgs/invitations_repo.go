package orgs

import (
	"context"
	"payssage/errs"
	"payssage/internal/sqlc"
	"payssage/models"
	"payssage/ports"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

type InvitationRepo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.InvitationRepo = (*InvitationRepo)(nil)

func NewInvitationRepo(q *sqlc.Queries) *InvitationRepo {
	return &InvitationRepo{q: q, dbe: database.NewErrorHandler(errs.ErrInvitationNotFound)}
}

func (repo *InvitationRepo) db(ctx context.Context) *sqlc.Queries {
	return database.Queries(ctx, repo.q)
}

func mapInvitation(src sqlc.Invitation) models.Invitation {
	return models.Invitation{
		ID: src.ID, OrganizationID: src.OrganizationID, Email: src.Email, Role: models.OrganizationRole(src.Role),
		InvitedBy: src.InvitedBy, Status: src.Status, ExpiresAt: src.ExpiresAt, CreatedAt: src.CreatedAt,
	}
}

func (repo *InvitationRepo) Create(ctx context.Context, i models.Invitation) (*models.Invitation, error) {
	err := repo.db(ctx).ExpireInvitations(ctx, i.OrganizationID)
	if err != nil {
		return nil, repo.dbe(err)
	}
	row, err := repo.db(ctx).CreateInvitation(ctx, sqlc.CreateInvitationParams{
		OrganizationID: i.OrganizationID, Email: i.Email, Role: string(i.Role), InvitedBy: i.InvitedBy, ExpiresAt: i.ExpiresAt,
	})
	return database.One(row, err, repo.dbe, mapInvitation)
}

func (repo *InvitationRepo) CountRecent(ctx context.Context, orgID uuid.UUID) (int64, error) {
	n, err := repo.db(ctx).CountRecentInvitations(ctx, orgID)
	return n, repo.dbe(err)
}

func (repo *InvitationRepo) Get(ctx context.Context, id uuid.UUID) (*models.Invitation, error) {
	row, err := repo.db(ctx).GetInvitation(ctx, id)
	return database.One(row, err, repo.dbe, func(src sqlc.GetInvitationRow) models.Invitation {
		i := mapInvitation(src.Invitation)
		i.OrganizationName = src.OrganizationName
		return i
	})
}

func (repo *InvitationRepo) ListOpen(ctx context.Context, orgID *uuid.UUID, email *string) ([]models.Invitation, error) {
	rows, err := repo.db(ctx).ListInvitations(ctx, sqlc.ListInvitationsParams{OrganizationID: orgID, Email: email})
	return database.Many(rows, err, repo.dbe, func(src sqlc.ListInvitationsRow) models.Invitation {
		i := mapInvitation(src.Invitation)
		i.OrganizationName = src.OrganizationName
		return i
	})
}

func (repo *InvitationRepo) Answer(ctx context.Context, id uuid.UUID, status string) error {
	_, err := repo.db(ctx).AnswerInvitation(ctx, sqlc.AnswerInvitationParams{ID: id, Status: status})
	return repo.dbe(err)
}

func (repo *InvitationRepo) RevokeBy(ctx context.Context, orgID, invitedBy uuid.UUID) error {
	return repo.dbe(repo.db(ctx).RevokeInvitationsBy(ctx, sqlc.RevokeInvitationsByParams{OrganizationID: orgID, InvitedBy: invitedBy}))
}
