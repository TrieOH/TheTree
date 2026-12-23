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
	ListByProject(ctx context.Context, projectID uuid.UUID, status *models.InvitationStatus) ([]models.Invitation, error)
	CountActivePendingByProject(ctx context.Context, projectID uuid.UUID) (int, error)
	ExpireStaleForProjectEmail(ctx context.Context, projectID uuid.UUID, email string) ([]uuid.UUID, error)
	RevokeForProject(ctx context.Context, id, projectID uuid.UUID) (*models.Invitation, error)
	ResendForProject(ctx context.Context, id, projectID uuid.UUID, tokenHash string, expiresAt time.Time) (*models.Invitation, error)
	// Accept atomically transitions an unexpired pending invitation to accepted;
	// returns not-found if already responded to or expired.
	Accept(ctx context.Context, id, acceptedBy uuid.UUID) (*models.Invitation, error)
	// Decline atomically transitions an unexpired pending invitation to declined;
	// returns not-found if already responded to or expired.
	Decline(ctx context.Context, id uuid.UUID) (*models.Invitation, error)
	ListPendingForEmail(ctx context.Context, email string) ([]models.PendingInvitationTarget, error)
	ExpirePending(ctx context.Context) ([]models.ExpiredInvitation, error)
}

type InvitationBackfiller interface {
	BackfillNotificationsForActor(ctx context.Context, actorID uuid.UUID, email string) error
}
