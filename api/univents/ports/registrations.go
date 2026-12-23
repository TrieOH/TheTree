package ports

import (
	"context"
	"univents/models"
	"uuid"
)

type RegistrationRepo interface {
	GetByID(ctx context.Context, id uuid.UUID) (*models.Registration, error)
	ListByIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]models.Registration, error)
	CountConfirmedByEdition(ctx context.Context, editionID uuid.UUID) (int64, error)
	// GetActiveByEditionAndAttendee returns the active (pending or confirmed)
	// registration, or database.ErrNotFound if none.
	GetActiveByEditionAndAttendee(ctx context.Context, editionID, attendeeID uuid.UUID) (*models.Registration, error)
	// GetActiveByEditionAndAttendeeEmail returns the active email-only
	// registration (attendee_user_id IS NULL), or database.ErrNotFound if none.
	GetActiveByEditionAndAttendeeEmail(ctx context.Context, editionID uuid.UUID, attendeeEmail string) (*models.Registration, error)
	ListActiveByEditionAndAttendees(ctx context.Context, editionID uuid.UUID, attendeeIDs []uuid.UUID) ([]models.Registration, error)
	ListActiveByEditionAndAttendeeEmails(ctx context.Context, editionID uuid.UUID, attendeeEmails []string) ([]models.Registration, error)
	// ClaimByAttendeeEmail assigns an active email-only registration to userID,
	// returning database.ErrNotFound if none exists.
	ClaimByAttendeeEmail(ctx context.Context, editionID uuid.UUID, attendeeEmail string, userID uuid.UUID) (*models.Registration, error)
	// ClaimAllByAttendeeEmail assigns all active email-only registrations for
	// attendeeEmail across editions to userID, returning an empty slice when
	// none exist.
	ClaimAllByAttendeeEmail(ctx context.Context, attendeeEmail string, userID uuid.UUID) ([]*models.Registration, error)
	Create(ctx context.Context, toCreate *models.Registration) (*models.Registration, error)
	CreateBatch(ctx context.Context, editionID, purchaserID uuid.UUID, status models.RegistrationStatus, toCreate []models.Registration) ([]models.Registration, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status models.RegistrationStatus, reason *string) (*models.Registration, error)
	UpdateStatusBatch(ctx context.Context, ids []uuid.UUID, status models.RegistrationStatus, reason *string) ([]models.Registration, error)
}
