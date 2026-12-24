package ports

import (
	"context"
	"payssage/models"
	"uuid"
)

type InvitationRepo interface {
	// Create ends the expired ones first.
	Create(ctx context.Context, toCreate models.Invitation) (*models.Invitation, error)
	// CountRecent is how many the organization sent in the last day.
	CountRecent(ctx context.Context, orgID uuid.UUID) (int64, error)
	Get(ctx context.Context, id uuid.UUID) (*models.Invitation, error)
	// ListOpen is by organization or by email.
	ListOpen(ctx context.Context, orgID *uuid.UUID, email *string) ([]models.Invitation, error)
	// Answer ends an open one, and answers database.ErrNotFound for any other.
	Answer(ctx context.Context, id uuid.UUID, status string) error
	RevokeBy(ctx context.Context, orgID, invitedBy uuid.UUID) error
}

type TransferRepo interface {
	// Create ends the expired ones first.
	Create(ctx context.Context, toCreate models.Transfer) (*models.Transfer, error)
	ListOpen(ctx context.Context, actorID uuid.UUID) ([]models.Transfer, error)
	GetOpen(ctx context.Context, id uuid.UUID) (*models.Transfer, error)
	// Answer ends an open one, and answers database.ErrNotFound for any other.
	Answer(ctx context.Context, id uuid.UUID, status string) error
}
