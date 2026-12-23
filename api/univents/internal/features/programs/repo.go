package programs

import (
	"context"
	"errors"
	"univents/errs"
	"univents/internal/sqlc"
	"univents/models"
	"univents/ports"
	"uuid"

	"github.com/TrieOH/ts/kit/database"

	"github.com/jackc/pgx/v5"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.ProgramParticipationRepo = (*Repo)(nil)

var (
	_ ports.ProgramRepo           = (*Repo)(nil)
	_ ports.ProgramOccurrenceRepo = (*Repo)(nil)
)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{
		q:   q,
		dbe: database.NewErrorHandler(errs.ErrProgramNotFound),
	}
}

func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func mapProgram(src sqlc.Program) models.Program {
	return models.Program{
		ID:             src.ID,
		EditionID:      src.EditionID,
		Kind:           models.ProgramKind(src.Kind),
		Name:           src.Name,
		Description:    src.Description,
		MinAccessLevel: src.MinAccessLevel,
		StaffOnly:      src.StaffOnly,
		BannerURL:      src.BannerUrl,
		CreatedAt:      src.CreatedAt,
		UpdatedAt:      src.UpdatedAt,
		DeletedAt:      src.DeletedAt,
	}
}

func mapProgramOccurrence(src sqlc.ProgramOccurrence) models.ProgramOccurrence {
	return models.ProgramOccurrence{
		ID:          src.ID,
		ProgramID:   src.ProgramID,
		EditionID:   src.EditionID,
		StartsAt:    src.StartsAt,
		EndsAt:      src.EndsAt,
		MaxCapacity: src.MaxCapacity,
		CreatedAt:   src.CreatedAt,
		UpdatedAt:   src.UpdatedAt,
		DeletedAt:   src.DeletedAt,
	}
}

func mapParticipation(src sqlc.ProgramParticipation) models.ProgramParticipation {
	return models.ProgramParticipation{
		ID:             src.ID,
		EditionID:      src.EditionID,
		OccurrenceID:   src.OccurrenceID,
		RegistrationID: src.RegistrationID,
		Status:         models.ProgramParticipationStatus(src.Status),
		CreatedAt:      src.CreatedAt,
		UpdatedAt:      src.UpdatedAt,
	}
}

func mapMyParticipation(src sqlc.ListActiveProgramParticipationsByEditionAndRegistrationRow) models.MyParticipation {
	return models.MyParticipation{
		ID:             src.ParticipationID,
		EditionID:      src.EditionID,
		OccurrenceID:   src.OccurrenceID,
		RegistrationID: src.RegistrationID,
		Status:         models.ProgramParticipationStatus(src.Status),
		CreatedAt:      src.ParticipationCreatedAt,
		UpdatedAt:      src.ParticipationUpdatedAt,
		Program: models.Program{
			ID:             src.ProgramID,
			EditionID:      src.EditionID,
			Kind:           models.ProgramKind(src.ProgramKind),
			Name:           src.ProgramName,
			Description:    src.ProgramDescription,
			MinAccessLevel: src.ProgramMinAccessLevel,
			StaffOnly:      src.ProgramStaffOnly,
			BannerURL:      src.ProgramBannerUrl,
		},
		Occurrence: models.ProgramOccurrence{
			ID:          src.OccurrenceID,
			ProgramID:   src.ProgramID,
			EditionID:   src.EditionID,
			StartsAt:    src.OccurrenceStartsAt,
			EndsAt:      src.OccurrenceEndsAt,
			MaxCapacity: src.OccurrenceMaxCapacity,
		},
	}
}

func mapParticipant(src sqlc.ListProgramParticipationsByOccurrenceRow) models.ProgramParticipant {
	return models.ProgramParticipant{
		ID:             src.ParticipationID,
		OccurrenceID:   src.OccurrenceID,
		RegistrationID: src.RegistrationID,
		Status:         models.ProgramParticipationStatus(src.Status),
		CreatedAt:      src.ParticipationCreatedAt,
		UpdatedAt:      src.ParticipationUpdatedAt,
		AttendeeUserID: src.AttendeeUserID,
		AttendeeEmail:  src.AttendeeEmail,
		AttendeeName:   src.AttendeeName,
	}
}

func (repo *Repo) Create(ctx context.Context, toCreate *models.Program) (*models.Program, error) {
	result, err := repo.db(ctx).CreateProgram(ctx, sqlc.CreateProgramParams{
		EditionID:      toCreate.EditionID,
		Kind:           string(toCreate.Kind),
		Name:           toCreate.Name,
		Description:    toCreate.Description,
		MinAccessLevel: toCreate.MinAccessLevel,
		StaffOnly:      toCreate.StaffOnly,
	})
	return database.One(result, err, repo.dbe, mapProgram)
}

func (repo *Repo) CreateOccurrence(ctx context.Context, toCreate *models.ProgramOccurrence) (*models.ProgramOccurrence, error) {
	result, err := repo.db(ctx).CreateProgramOccurrence(ctx, sqlc.CreateProgramOccurrenceParams{
		ProgramID:   toCreate.ProgramID,
		EditionID:   toCreate.EditionID,
		StartsAt:    toCreate.StartsAt,
		EndsAt:      toCreate.EndsAt,
		MaxCapacity: toCreate.MaxCapacity,
	})
	return database.One(result, err, repo.dbe, mapProgramOccurrence)
}

func (repo *Repo) Delete(ctx context.Context, id uuid.UUID) (*models.Program, error) {
	result, err := repo.db(ctx).DeleteProgram(ctx, id)
	return database.One(result, err, repo.dbe, mapProgram)
}

func (repo *Repo) DeleteOccurrence(ctx context.Context, id uuid.UUID) (*models.ProgramOccurrence, error) {
	result, err := repo.db(ctx).DeleteProgramOccurrence(ctx, id)
	return database.One(result, err, repo.dbe, mapProgramOccurrence)
}

func (repo *Repo) GetByID(ctx context.Context, id uuid.UUID) (*models.Program, error) {
	result, err := repo.db(ctx).GetProgramByID(ctx, id)
	return database.One(result, err, repo.dbe, mapProgram)
}

func (repo *Repo) GetOccurrenceByID(ctx context.Context, id uuid.UUID) (*models.ProgramOccurrence, error) {
	result, err := repo.db(ctx).GetProgramOccurrenceByID(ctx, id)
	return database.One(result, err, repo.dbe, mapProgramOccurrence)
}

// GetOccurrenceByIDForUpdate locks the occurrence row for the enclosing transaction.
func (repo *Repo) GetOccurrenceByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.ProgramOccurrence, error) {
	result, err := repo.db(ctx).GetProgramOccurrenceByIDForUpdate(ctx, id)
	return database.One(result, err, repo.dbe, mapProgramOccurrence)
}

func (repo *Repo) ListByEdition(ctx context.Context, editionID uuid.UUID) ([]models.Program, error) {
	results, err := repo.db(ctx).ListProgramsByEdition(ctx, editionID)
	return database.Many(results, err, repo.dbe, mapProgram)
}

func (repo *Repo) ListOccurrencesByProgram(ctx context.Context, programID uuid.UUID) ([]models.ProgramOccurrence, error) {
	results, err := repo.db(ctx).ListProgramOccurrencesByProgram(ctx, programID)
	return database.Many(results, err, repo.dbe, mapProgramOccurrence)
}

func (repo *Repo) ListOccurrencesByEdition(ctx context.Context, editionID uuid.UUID) ([]models.ProgramOccurrence, error) {
	results, err := repo.db(ctx).ListProgramOccurrencesByEdition(ctx, editionID)
	return database.Many(results, err, repo.dbe, mapProgramOccurrence)
}

func (repo *Repo) CreateParticipation(ctx context.Context, toCreate *models.ProgramParticipation) (*models.ProgramParticipation, error) {
	result, err := repo.db(ctx).CreateProgramParticipation(ctx, sqlc.CreateProgramParticipationParams{
		EditionID:      toCreate.EditionID,
		OccurrenceID:   toCreate.OccurrenceID,
		RegistrationID: toCreate.RegistrationID,
		Status:         string(toCreate.Status),
	})
	return database.One(result, err, repo.dbe, mapParticipation)
}

func (repo *Repo) UpdateParticipationStatus(ctx context.Context, id uuid.UUID, status models.ProgramParticipationStatus) (*models.ProgramParticipation, error) {
	result, err := repo.db(ctx).UpdateProgramParticipationStatus(ctx, sqlc.UpdateProgramParticipationStatusParams{
		ID:     id,
		Status: string(status),
	})
	return database.One(result, err, repo.dbe, mapParticipation)
}

// UpsertAttended inserts an attended participation or flips an existing active row to attended.
func (repo *Repo) UpsertAttended(ctx context.Context, editionID, occurrenceID, registrationID uuid.UUID) (*models.ProgramParticipation, error) {
	result, err := repo.db(ctx).UpsertParticipationAttended(ctx, sqlc.UpsertParticipationAttendedParams{
		EditionID:      editionID,
		OccurrenceID:   occurrenceID,
		RegistrationID: registrationID,
	})
	return database.One(result, err, repo.dbe, mapParticipation)
}

func (repo *Repo) GetParticipationByID(ctx context.Context, id uuid.UUID) (*models.ProgramParticipation, error) {
	result, err := repo.db(ctx).GetProgramParticipationByID(ctx, id)
	return database.One(result, err, repo.dbe, mapParticipation)
}

func (repo *Repo) GetActiveByOccurrenceAndRegistration(ctx context.Context, occurrenceID, registrationID uuid.UUID) (*models.ProgramParticipation, error) {
	result, err := repo.db(ctx).GetActiveProgramParticipationByOccurrenceAndRegistration(ctx, sqlc.GetActiveProgramParticipationByOccurrenceAndRegistrationParams{
		OccurrenceID:   occurrenceID,
		RegistrationID: registrationID,
	})
	return database.One(result, err, repo.dbe, mapParticipation)
}

func (repo *Repo) CountActiveByOccurrence(ctx context.Context, occurrenceID uuid.UUID) (int64, error) {
	count, err := repo.db(ctx).CountActiveProgramParticipationsByOccurrence(ctx, occurrenceID)
	return count, repo.dbe(err)
}

// UpdateParticipationStatusIfRegistered updates status only if currently 'registered', returning (nil, nil) on a guard miss.
func (repo *Repo) UpdateParticipationStatusIfRegistered(ctx context.Context, id uuid.UUID, status models.ProgramParticipationStatus) (*models.ProgramParticipation, error) {
	result, err := repo.db(ctx).UpdateProgramParticipationStatusIfRegistered(ctx, sqlc.UpdateProgramParticipationStatusIfRegisteredParams{
		ID:     id,
		Status: string(status),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			//nolint:nilnil // guard missed — the caller maps it to 409
			return nil, nil
		}
		return nil, repo.dbe(err)
	}
	return new(mapParticipation(result)), nil
}

// UpdateParticipationStatusIfNotCancelled updates status only if not 'cancelled', returning (nil, nil) on a guard miss.
func (repo *Repo) UpdateParticipationStatusIfNotCancelled(ctx context.Context, id uuid.UUID, status models.ProgramParticipationStatus) (*models.ProgramParticipation, error) {
	result, err := repo.db(ctx).UpdateProgramParticipationStatusIfNotCancelled(ctx, sqlc.UpdateProgramParticipationStatusIfNotCancelledParams{
		ID:     id,
		Status: string(status),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			//nolint:nilnil // guard missed — the caller maps it to 409
			return nil, nil
		}
		return nil, repo.dbe(err)
	}
	return new(mapParticipation(result)), nil
}

func (repo *Repo) ListActiveByEditionAndRegistration(ctx context.Context, editionID, registrationID uuid.UUID) ([]models.MyParticipation, error) {
	rows, err := repo.db(ctx).ListActiveProgramParticipationsByEditionAndRegistration(ctx, sqlc.ListActiveProgramParticipationsByEditionAndRegistrationParams{
		EditionID:      editionID,
		RegistrationID: registrationID,
	})
	return database.Many(rows, err, repo.dbe, mapMyParticipation)
}

func (repo *Repo) ListByOccurrence(ctx context.Context, occurrenceID uuid.UUID) ([]models.ProgramParticipant, error) {
	rows, err := repo.db(ctx).ListProgramParticipationsByOccurrence(ctx, occurrenceID)
	return database.Many(rows, err, repo.dbe, mapParticipant)
}

func (repo *Repo) Patch(ctx context.Context, id uuid.UUID, program *models.Program) (*models.Program, error) {
	result, err := repo.db(ctx).PatchProgram(ctx, sqlc.PatchProgramParams{
		Kind:           string(program.Kind),
		Name:           program.Name,
		Description:    program.Description,
		MinAccessLevel: program.MinAccessLevel,
		StaffOnly:      program.StaffOnly,
		BannerUrl:      program.BannerURL,
		ID:             id,
	})
	return database.One(result, err, repo.dbe, mapProgram)
}

func (repo *Repo) PatchOccurrence(ctx context.Context, id uuid.UUID, occurrence *models.ProgramOccurrence) (*models.ProgramOccurrence, error) {
	result, err := repo.db(ctx).PatchProgramOccurrence(ctx, sqlc.PatchProgramOccurrenceParams{
		StartsAt:    occurrence.StartsAt,
		EndsAt:      occurrence.EndsAt,
		MaxCapacity: occurrence.MaxCapacity,
		ID:          id,
	})
	return database.One(result, err, repo.dbe, mapProgramOccurrence)
}
