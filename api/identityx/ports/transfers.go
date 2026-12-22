package ports

import (
	"IdentityX/models"
	"context"
	"time"
	"uuid"
)

// NewTransfer is what is offered to whom.
type NewTransfer struct {
	ProjectID        *uuid.UUID
	OrganizationID   *uuid.UUID
	ToOrganizationID *uuid.UUID
	FromOwnerID      uuid.UUID
	ToOwnerID        uuid.UUID
	ExpiresAt        time.Time
}

// TransferRepo stores the projects and organizations offered to a new owner.
type TransferRepo interface {
	Create(ctx context.Context, in NewTransfer) (*models.OwnershipTransfer, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.OwnershipTransfer, error)
	// GetPending is what the project, or the organization, waits on.
	GetPending(ctx context.Context, projectID, organizationID *uuid.UUID) (*models.OwnershipTransfer, error)
	ListPendingTo(ctx context.Context, ownerID uuid.UUID) ([]models.OwnershipTransfer, error)
	// Close ends a pending transfer, false when it wasn't pending any more.
	Close(ctx context.Context, id uuid.UUID, status models.TransferStatus) (bool, error)
	// CancelOf cancels what is pending of a project, or of an organization,
	// its projects and the projects offered to it, and returns the ids.
	CancelOf(ctx context.Context, projectID, organizationID *uuid.UUID) ([]uuid.UUID, error)
	// CancelOfBanned cancels what the person was offered, and what they
	// offered of their personal projects, and returns the ids.
	CancelOfBanned(ctx context.Context, actorID uuid.UUID) ([]uuid.UUID, error)
	// Expire ends what nobody answered in time, and returns the ids.
	Expire(ctx context.Context) ([]uuid.UUID, error)
}
