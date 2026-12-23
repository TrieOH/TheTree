package ports

import (
	"context"
	"univents/models"
	"uuid"
)

type ProgramParticipationRepo interface {
	CreateParticipation(ctx context.Context, toCreate *models.ProgramParticipation) (*models.ProgramParticipation, error)
	UpdateParticipationStatus(ctx context.Context, id uuid.UUID, status models.ProgramParticipationStatus) (*models.ProgramParticipation, error)
	GetParticipationByID(ctx context.Context, id uuid.UUID) (*models.ProgramParticipation, error)
	// GetActiveByOccurrenceAndRegistration returns the active participation,
	// or database.ErrNotFound if none.
	GetActiveByOccurrenceAndRegistration(ctx context.Context, occurrenceID, registrationID uuid.UUID) (*models.ProgramParticipation, error)
	CountActiveByOccurrence(ctx context.Context, occurrenceID uuid.UUID) (int64, error)
	// UpdateParticipationStatusIfRegistered updates only 'registered' rows,
	// returning (nil, nil) if the row is in another status.
	UpdateParticipationStatusIfRegistered(ctx context.Context, id uuid.UUID, status models.ProgramParticipationStatus) (*models.ProgramParticipation, error)
	// UpdateParticipationStatusIfNotCancelled updates any non-cancelled row,
	// returning (nil, nil) if already cancelled.
	UpdateParticipationStatusIfNotCancelled(ctx context.Context, id uuid.UUID, status models.ProgramParticipationStatus) (*models.ProgramParticipation, error)
	// UpsertAttended inserts an attended participation or updates an existing
	// active row to attended.
	UpsertAttended(ctx context.Context, editionID, occurrenceID, registrationID uuid.UUID) (*models.ProgramParticipation, error)
	ListActiveByEditionAndRegistration(ctx context.Context, editionID, registrationID uuid.UUID) ([]models.MyParticipation, error)
	ListByOccurrence(ctx context.Context, occurrenceID uuid.UUID) ([]models.ProgramParticipant, error)
}
