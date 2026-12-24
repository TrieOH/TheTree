package programs

import (
	"context"
	"errors"
	"univents/errs"
	"univents/internal/authz"
	"univents/internal/notify"
	"univents/internal/sqlc"
	"univents/models"
	"uuid"

	"github.com/TrieOH/ts/kit/database"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Deps struct {
	DB      *sqlc.DB
	Authz   *authz.Service
	Changes notify.Publisher
	Tx      database.TxRunner
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// ── Programs ─────────────────────────────────────────────────────────────

func (o *Operations) ListEditionPrograms(ctx context.Context, editionID uuid.UUID) ([]models.Program, error) {
	return o.DB.ListProgramsByEdition(ctx, editionID)
}

func (o *Operations) GetProgram(ctx context.Context, programID uuid.UUID) (*models.Program, error) {
	return o.DB.GetProgramByID(ctx, programID)
}

func (o *Operations) CreateProgram(ctx context.Context, payload models.CreateProgramInput) (*models.Program, error) {
	_, err := o.Authz.Edition(ctx, payload.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.CreateProgram(ctx, sqlc.CreateProgramParams{
		EditionID:      payload.EditionID,
		Kind:           payload.Kind,
		Name:           payload.Name,
		Description:    payload.Description,
		MinAccessLevel: payload.MinAccessLevel,
		StaffOnly:      payload.StaffOnly != nil && *payload.StaffOnly,
	})
}

// manage lets an event's admins at one of its programs.
func (o *Operations) manage(ctx context.Context, programID uuid.UUID) (*models.Program, error) {
	program, err := o.DB.GetProgramByID(ctx, programID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Edition(ctx, program.EditionID, models.EventMemberRoleAdmin)
	return program, err
}

// PatchProgram updates the program. Left out, the access level, staff_only
// and the banner keep their values; the description is cleared.
func (o *Operations) PatchProgram(ctx context.Context, payload models.PatchProgramInput) (*models.Program, error) {
	_, err := o.manage(ctx, payload.ProgramID)
	if err != nil {
		return nil, err
	}
	return o.DB.PatchProgram(ctx, sqlc.PatchProgramParams{
		ID:   payload.ProgramID,
		Kind: payload.Kind, Name: payload.Name, Description: payload.Description, StaffOnly: payload.StaffOnly,
		SetMinAccessLevel: payload.MinAccessLevel.Set, MinAccessLevel: payload.MinAccessLevel.Value,
		SetBannerUrl: payload.BannerURL.Set, BannerUrl: payload.BannerURL.Value,
	})
}

func (o *Operations) DeleteProgram(ctx context.Context, programID uuid.UUID) (*models.Program, error) {
	_, err := o.manage(ctx, programID)
	if err != nil {
		return nil, err
	}
	return o.DB.DeleteProgram(ctx, programID)
}

// ── Occurrences ──────────────────────────────────────────────────────────

func (o *Operations) ListProgramOccurrences(ctx context.Context, programID uuid.UUID) ([]models.ProgramOccurrence, error) {
	return o.DB.ListProgramOccurrencesByProgram(ctx, programID)
}

func (o *Operations) ListEditionOccurrences(ctx context.Context, editionID uuid.UUID) ([]models.ProgramOccurrence, error) {
	return o.DB.ListProgramOccurrencesByEdition(ctx, editionID)
}

func (o *Operations) GetOccurrence(ctx context.Context, occurrenceID uuid.UUID) (*models.ProgramOccurrence, error) {
	return o.DB.GetProgramOccurrenceByID(ctx, occurrenceID)
}

func (o *Operations) CreateProgramOccurrence(ctx context.Context, payload models.CreateProgramOccurrenceInput) (*models.ProgramOccurrence, error) {
	program, err := o.manage(ctx, payload.ProgramID)
	if err != nil {
		return nil, err
	}
	return o.DB.CreateProgramOccurrence(ctx, sqlc.CreateProgramOccurrenceParams{
		ProgramID:   payload.ProgramID,
		EditionID:   program.EditionID,
		StartsAt:    payload.StartsAt,
		EndsAt:      payload.EndsAt,
		MaxCapacity: payload.MaxCapacity,
	})
}

// occurrence lets those with a role in an event at one of its occurrences.
func (o *Operations) occurrence(ctx context.Context, occurrenceID uuid.UUID, minRole models.EventMemberRole) (*models.ProgramOccurrence, error) {
	occ, err := o.DB.GetProgramOccurrenceByID(ctx, occurrenceID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Edition(ctx, occ.EditionID, minRole)
	return occ, err
}

func (o *Operations) PatchOccurrence(ctx context.Context, payload models.PatchProgramOccurrenceInput) (*models.ProgramOccurrence, error) {
	_, err := o.occurrence(ctx, payload.OccurrenceID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.PatchProgramOccurrence(ctx, sqlc.PatchProgramOccurrenceParams{
		StartsAt:    payload.StartsAt,
		EndsAt:      payload.EndsAt,
		MaxCapacity: payload.MaxCapacity,
		ID:          payload.OccurrenceID,
	})
}

func (o *Operations) DeleteOccurrence(ctx context.Context, occurrenceID uuid.UUID) (*models.ProgramOccurrence, error) {
	_, err := o.occurrence(ctx, occurrenceID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.DeleteProgramOccurrence(ctx, occurrenceID)
}

// ── Participations ───────────────────────────────────────────────────────

// CheckInOccurrence marks an attendee present at a checkpoint occurrence.
// Checkpoints are pass-through (no prior registration); re-scanning is
// idempotent.
func (o *Operations) CheckInOccurrence(ctx context.Context, occurrenceID, attendeeID uuid.UUID) (*models.ProgramParticipation, error) {
	occ, err := o.occurrence(ctx, occurrenceID, models.EventMemberRoleStaff)
	if err != nil {
		return nil, err
	}

	program, err := o.DB.GetProgramByID(ctx, occ.ProgramID)
	if err != nil {
		return nil, err
	}
	if program.Kind != models.ProgramKindCheckpoint {
		return nil, errs.ErrCheckInNotCheckpoint
	}

	reg, err := o.DB.GetActiveByEditionAndAttendee(ctx, sqlc.GetActiveByEditionAndAttendeeParams{EditionID: occ.EditionID, AttendeeUserID: &attendeeID})
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, errs.ErrTicketRequiredForCheckpoint
		}
		return nil, err
	}
	if reg.Status != models.RegistrationStatusConfirmed {
		return nil, errs.ErrTicketPaymentPending
	}
	err = o.checkProgramAccess(ctx, program, reg, attendeeID)
	if err != nil {
		return nil, err
	}

	return o.DB.UpsertParticipationAttended(ctx, sqlc.UpsertParticipationAttendedParams{
		EditionID:      occ.EditionID,
		OccurrenceID:   occurrenceID,
		RegistrationID: reg.ID,
	})
}

// RegisterOccurrence signs the caller up for an activity occurrence, locking
// the occurrence row to prevent overselling capacity, then publishes a stock
// delta.
func (o *Operations) RegisterOccurrence(ctx context.Context, caller *idx.Identity, occurrenceID uuid.UUID) (*models.ProgramParticipation, error) {
	occ, err := o.DB.GetProgramOccurrenceByID(ctx, occurrenceID)
	if err != nil {
		return nil, err
	}

	reg, program, err := o.checkEligible(ctx, occ, caller.Sub.ID)
	if err != nil {
		return nil, err
	}
	if program.Kind == models.ProgramKindCheckpoint {
		return nil, errs.ErrRegisterForCheckpoint
	}

	var part *models.ProgramParticipation
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		occ, err := o.DB.GetProgramOccurrenceByIDForUpdate(ctx, occurrenceID)
		if err != nil {
			return err
		}

		_, err = o.DB.GetActiveProgramParticipationByOccurrenceAndRegistration(ctx, sqlc.GetActiveProgramParticipationByOccurrenceAndRegistrationParams{
			OccurrenceID:   occurrenceID,
			RegistrationID: reg.ID,
		})
		if err == nil {
			return errs.ErrAlreadyRegistered
		}
		if !errors.Is(err, database.ErrNotFound) {
			return err
		}

		count, err := o.DB.CountActiveProgramParticipationsByOccurrence(ctx, occurrenceID)
		if err != nil {
			return err
		}
		if occ.MaxCapacity != nil && count >= int64(*occ.MaxCapacity) {
			return errs.ErrOccurrenceFull
		}

		part, err = o.DB.CreateProgramParticipation(ctx, sqlc.CreateProgramParticipationParams{
			EditionID:      occ.EditionID,
			OccurrenceID:   occurrenceID,
			RegistrationID: reg.ID,
			Status:         models.ProgramParticipationStatusRegistered,
		})
		return err
	})
	if err != nil {
		return nil, err
	}

	o.Changes.Stock(ctx, occ.EditionID, occurrenceID)
	return part, nil
}

// checkEligible is the ticket that lets a user into an activity's occurrence,
// and the activity.
func (o *Operations) checkEligible(ctx context.Context, occ *models.ProgramOccurrence, userID uuid.UUID) (*models.Registration, *models.Program, error) {
	reg, err := o.DB.GetActiveByEditionAndAttendee(ctx, sqlc.GetActiveByEditionAndAttendeeParams{EditionID: occ.EditionID, AttendeeUserID: &userID})
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, nil, errs.ErrTicketRequiredForActivity
		}
		return nil, nil, err
	}
	if reg.Status != models.RegistrationStatusConfirmed {
		return nil, nil, errs.ErrTicketRequiredForActivity
	}

	program, err := o.DB.GetProgramByID(ctx, occ.ProgramID)
	if err != nil {
		return nil, nil, err
	}
	err = o.checkProgramAccess(ctx, program, reg, userID)
	if err != nil {
		return nil, nil, err
	}
	return reg, program, nil
}

func (o *Operations) checkProgramAccess(ctx context.Context, program *models.Program, reg *models.Registration, userID uuid.UUID) error {
	if program.StaffOnly {
		edition, err := o.DB.GetEditionByID(ctx, program.EditionID)
		if err != nil {
			return err
		}
		err = o.Authz.EventFor(ctx, userID, edition.EventID, models.EventMemberRoleStaff)
		if err != nil {
			return err
		}
	}

	if program.MinAccessLevel != nil {
		ticket, err := o.DB.GetTicketTypeByID(ctx, reg.TicketTypeID)
		if err != nil {
			return err
		}
		if ticket.AccessLevel < *program.MinAccessLevel {
			return &errs.AccessLevelError{Kind: string(program.Kind)}
		}
	}
	return nil
}

// DeregisterOccurrence cancels the caller's occurrence sign-up. Only
// 'registered' rows can be cancelled; attended or no_show rows return
// ErrRegistrationLocked.
func (o *Operations) DeregisterOccurrence(ctx context.Context, caller *idx.Identity, occurrenceID uuid.UUID) (*models.ProgramParticipation, error) {
	occ, err := o.DB.GetProgramOccurrenceByID(ctx, occurrenceID)
	if err != nil {
		return nil, err
	}

	reg, err := o.DB.GetActiveByEditionAndAttendee(ctx, sqlc.GetActiveByEditionAndAttendeeParams{EditionID: occ.EditionID, AttendeeUserID: &caller.Sub.ID})
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, errs.ErrNotRegistered
		}
		return nil, err
	}
	part, err := o.DB.GetActiveProgramParticipationByOccurrenceAndRegistration(ctx, sqlc.GetActiveProgramParticipationByOccurrenceAndRegistrationParams{
		OccurrenceID:   occurrenceID,
		RegistrationID: reg.ID,
	})
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, errs.ErrNotRegistered
		}
		return nil, err
	}

	updated, err := o.DB.UpdateProgramParticipationStatusIfRegistered(ctx, sqlc.UpdateProgramParticipationStatusIfRegisteredParams{
		ID: part.ID, Status: models.ProgramParticipationStatusCancelled,
	})
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, errs.ErrRegistrationLocked
	}

	o.Changes.Stock(ctx, occ.EditionID, occurrenceID)
	return updated, nil
}

// MarkParticipationAttended flips any non-cancelled participation to attended
// (idempotent; allows no_show→attended). Cancelled participations return
// ErrParticipationCancelled.
func (o *Operations) MarkParticipationAttended(ctx context.Context, participationID uuid.UUID) (*models.ProgramParticipation, error) {
	part, err := o.DB.GetProgramParticipationByID(ctx, participationID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Edition(ctx, part.EditionID, models.EventMemberRoleStaff)
	if err != nil {
		return nil, err
	}

	updated, err := o.DB.UpdateProgramParticipationStatusIfNotCancelled(ctx, sqlc.UpdateProgramParticipationStatusIfNotCancelledParams{
		ID: participationID, Status: models.ProgramParticipationStatusAttended,
	})
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, errs.ErrParticipationCancelled
	}
	return updated, nil
}

// ListMyParticipations returns the caller's active sign-ups in the edition,
// or nil if the caller holds no active registration.
func (o *Operations) ListMyParticipations(ctx context.Context, caller *idx.Identity, editionID uuid.UUID) ([]models.MyParticipation, error) {
	_, err := o.DB.GetEditionByID(ctx, editionID)
	if err != nil {
		return nil, err
	}

	reg, err := o.DB.GetActiveByEditionAndAttendee(ctx, sqlc.GetActiveByEditionAndAttendeeParams{EditionID: editionID, AttendeeUserID: &caller.Sub.ID})
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return o.DB.ListActiveProgramParticipationsByEditionAndRegistration(ctx, sqlc.ListActiveProgramParticipationsByEditionAndRegistrationParams{
		EditionID:      editionID,
		RegistrationID: reg.ID,
	})
}

func (o *Operations) ListOccurrenceParticipants(ctx context.Context, occurrenceID uuid.UUID) ([]models.ProgramParticipant, error) {
	_, err := o.occurrence(ctx, occurrenceID, models.EventMemberRoleStaff)
	if err != nil {
		return nil, err
	}
	return o.DB.ListProgramParticipationsByOccurrence(ctx, occurrenceID)
}
