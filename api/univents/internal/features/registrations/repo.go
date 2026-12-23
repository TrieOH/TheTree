package registrations

import (
	"context"
	"univents/errs"
	"univents/internal/sqlc"
	"univents/models"
	"univents/ports"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.RegistrationRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{
		q:   q,
		dbe: database.NewErrorHandler(errs.ErrRegistrationNotFound),
	}
}

func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func (repo *Repo) ListByIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]models.Registration, error) {
	out := make(map[uuid.UUID]models.Registration, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := repo.db(ctx).ListRegistrationsByIDs(ctx, ids)
	if err != nil {
		return nil, repo.dbe(err)
	}
	for _, row := range rows {
		reg := mapRegistration(row)
		out[reg.ID] = reg
	}
	return out, nil
}

func mapRegistration(src sqlc.Registration) models.Registration {
	return models.Registration{
		ID:               src.ID,
		EditionID:        src.EditionID,
		TicketTypeID:     src.TicketTypeID,
		PurchaserID:      src.PurchaserID,
		AttendeeUserID:   src.AttendeeUserID,
		AttendeeEmail:    src.AttendeeEmail,
		AttendeeName:     src.AttendeeName,
		Status:           models.RegistrationStatus(src.Status),
		StatusReason:     src.StatusReason,
		PayssageIntentID: src.PayssageIntentID,
		CreatedAt:        src.CreatedAt,
		UpdatedAt:        src.UpdatedAt,
		DeletedAt:        src.DeletedAt,
	}
}

// ClaimAllByAttendeeEmail binds all active unclaimed gift registrations for attendeeEmail across editions to userID.
func (repo *Repo) ClaimAllByAttendeeEmail(ctx context.Context, attendeeEmail string, userID uuid.UUID) ([]*models.Registration, error) {
	rows, err := repo.db(ctx).ClaimAllByAttendeeEmail(ctx, sqlc.ClaimAllByAttendeeEmailParams{
		AttendeeEmail:  attendeeEmail,
		AttendeeUserID: &userID,
	})
	if err != nil {
		return nil, repo.dbe(err)
	}
	claimed := make([]*models.Registration, 0, len(rows))
	for _, row := range rows {
		claimed = append(claimed, new(mapRegistration(row)))
	}
	return claimed, nil
}

// ClaimByAttendeeEmail binds an active unclaimed gift registration in editionID for attendeeEmail to userID.
func (repo *Repo) ClaimByAttendeeEmail(ctx context.Context, editionID uuid.UUID, attendeeEmail string, userID uuid.UUID) (*models.Registration, error) {
	row, err := repo.db(ctx).ClaimRegistrationByEmail(ctx, sqlc.ClaimRegistrationByEmailParams{
		EditionID:      editionID,
		AttendeeEmail:  attendeeEmail,
		AttendeeUserID: &userID,
	})
	return database.One(row, err, repo.dbe, mapRegistration)
}

func (repo *Repo) CountConfirmedByEdition(ctx context.Context, editionID uuid.UUID) (int64, error) {
	count, err := repo.db(ctx).CountConfirmedByEdition(ctx, editionID)
	if err != nil {
		return 0, repo.dbe(err)
	}
	return count, nil
}

func (repo *Repo) Create(ctx context.Context, toCreate *models.Registration) (*models.Registration, error) {
	result, err := repo.db(ctx).CreateRegistration(ctx, sqlc.CreateRegistrationParams{
		EditionID:        toCreate.EditionID,
		TicketTypeID:     toCreate.TicketTypeID,
		PurchaserID:      toCreate.PurchaserID,
		AttendeeUserID:   toCreate.AttendeeUserID,
		AttendeeEmail:    toCreate.AttendeeEmail,
		AttendeeName:     toCreate.AttendeeName,
		Status:           string(toCreate.Status),
		StatusReason:     toCreate.StatusReason,
		PayssageIntentID: toCreate.PayssageIntentID,
	})
	return database.One(result, err, repo.dbe, mapRegistration)
}

func (repo *Repo) CreateBatch(ctx context.Context, editionID, purchaserID uuid.UUID, status models.RegistrationStatus, toCreate []models.Registration) ([]models.Registration, error) {
	if len(toCreate) == 0 {
		return nil, nil
	}
	ticketTypeIDs := make([]uuid.UUID, len(toCreate))
	attendeeUserIDs := make([]uuid.UUID, len(toCreate))
	attendeeEmails := make([]string, len(toCreate))
	attendeeNames := make([]string, len(toCreate))
	for i, r := range toCreate {
		ticketTypeIDs[i] = r.TicketTypeID
		if r.AttendeeUserID != nil {
			attendeeUserIDs[i] = *r.AttendeeUserID
		}
		attendeeEmails[i] = r.AttendeeEmail
		attendeeNames[i] = r.AttendeeName
	}
	rows, err := repo.db(ctx).CreateRegistrations(ctx, sqlc.CreateRegistrationsParams{
		EditionID:       editionID,
		TicketTypeIds:   ticketTypeIDs,
		PurchaserID:     purchaserID,
		AttendeeUserIds: attendeeUserIDs,
		AttendeeEmails:  attendeeEmails,
		AttendeeNames:   attendeeNames,
		Status:          string(status),
	})
	return database.Many(rows, err, repo.dbe, mapRegistration)
}

func (repo *Repo) UpdateStatus(ctx context.Context, id uuid.UUID, status models.RegistrationStatus, reason *string) (*models.Registration, error) {
	result, err := repo.db(ctx).UpdateRegistrationStatus(ctx, sqlc.UpdateRegistrationStatusParams{
		ID:           id,
		Status:       string(status),
		StatusReason: reason,
	})
	return database.One(result, err, repo.dbe, mapRegistration)
}

func (repo *Repo) UpdateStatusBatch(ctx context.Context, ids []uuid.UUID, status models.RegistrationStatus, reason *string) ([]models.Registration, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := repo.db(ctx).UpdateRegistrationStatuses(ctx, sqlc.UpdateRegistrationStatusesParams{
		Ids:          ids,
		Status:       string(status),
		StatusReason: reason,
	})
	return database.Many(rows, err, repo.dbe, mapRegistration)
}

// GetActiveByEditionAndAttendee returns the attendee's active (pending or confirmed) registration in editionID.
func (repo *Repo) GetActiveByEditionAndAttendee(ctx context.Context, editionID, attendeeID uuid.UUID) (*models.Registration, error) {
	row, err := repo.db(ctx).GetActiveByEditionAndAttendee(ctx, sqlc.GetActiveByEditionAndAttendeeParams{
		EditionID:      editionID,
		AttendeeUserID: &attendeeID,
	})
	return database.One(row, err, repo.dbe, mapRegistration)
}

// GetActiveByEditionAndAttendeeEmail returns an email-only attendee's active (pending or confirmed) registration in editionID.
func (repo *Repo) GetActiveByEditionAndAttendeeEmail(ctx context.Context, editionID uuid.UUID, attendeeEmail string) (*models.Registration, error) {
	row, err := repo.db(ctx).GetActiveByEditionAndAttendeeEmail(ctx, sqlc.GetActiveByEditionAndAttendeeEmailParams{
		EditionID:     editionID,
		AttendeeEmail: attendeeEmail,
	})
	return database.One(row, err, repo.dbe, mapRegistration)
}

func (repo *Repo) ListActiveByEditionAndAttendees(ctx context.Context, editionID uuid.UUID, attendeeIDs []uuid.UUID) ([]models.Registration, error) {
	if len(attendeeIDs) == 0 {
		return nil, nil
	}
	rows, err := repo.db(ctx).ListActiveByEditionAndAttendees(ctx, sqlc.ListActiveByEditionAndAttendeesParams{
		EditionID:       editionID,
		AttendeeUserIds: attendeeIDs,
	})
	return database.Many(rows, err, repo.dbe, mapRegistration)
}

func (repo *Repo) ListActiveByEditionAndAttendeeEmails(ctx context.Context, editionID uuid.UUID, attendeeEmails []string) ([]models.Registration, error) {
	if len(attendeeEmails) == 0 {
		return nil, nil
	}
	rows, err := repo.db(ctx).ListActiveByEditionAndAttendeeEmails(ctx, sqlc.ListActiveByEditionAndAttendeeEmailsParams{
		EditionID:      editionID,
		AttendeeEmails: attendeeEmails,
	})
	return database.Many(rows, err, repo.dbe, mapRegistration)
}

func (repo *Repo) GetByID(ctx context.Context, id uuid.UUID) (*models.Registration, error) {
	row, err := repo.db(ctx).GetRegistrationByID(ctx, id)
	return database.One(row, err, repo.dbe, mapRegistration)
}
