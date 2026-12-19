package ports

import (
	"IdentityX/models"
	"context"
	"time"
	"uuid"
)

type InvitationRepo interface {
	Create(ctx context.Context, inv models.Invitation) (*models.Invitation, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Invitation, error)
	GetByTokenHash(ctx context.Context, tokenHash string) (*models.Invitation, error)
	GetPreviewByTokenHash(ctx context.Context, tokenHash string) (*models.InvitationPreview, error)
	ListByOrganization(ctx context.Context, organizationID uuid.UUID, status *models.InvitationStatus) ([]models.Invitation, error)
	CountActivePendingByOrganization(ctx context.Context, organizationID uuid.UUID) (int, error)
	ExpireStaleForOrgEmail(ctx context.Context, organizationID uuid.UUID, email string) ([]uuid.UUID, error)
	RevokeForOrganization(ctx context.Context, id, organizationID uuid.UUID) (*models.Invitation, error)
	ResendForOrganization(ctx context.Context, id, organizationID uuid.UUID, tokenHash string, expiresAt time.Time) (*models.Invitation, error)
	Accept(ctx context.Context, id, acceptedBy uuid.UUID) (*models.Invitation, error)
	Decline(ctx context.Context, id uuid.UUID) (*models.Invitation, error)
	ListPendingForEmail(ctx context.Context, email string) ([]models.PendingInvitationTarget, error)
	ExpirePending(ctx context.Context) ([]models.ExpiredInvitation, error)
}

type InvitationBackfiller interface {
	BackfillNotificationsForActor(ctx context.Context, actorID uuid.UUID, email string) error
}
