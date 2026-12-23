package programs

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"univents/errs"
	"univents/internal/authz"
	"univents/internal/cachetags"
	"univents/internal/notify"
	"univents/models"
	"univents/ports"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/telemetry"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Notifier interface {
	Notify(ctx context.Context, channel, payload string) error
}

const channelUniventsChanges = notify.Channel

type Deps struct {
	Events         ports.EventRepo
	Editions       ports.EditionRepo
	Programs       ports.ProgramRepo
	Occurrences    ports.ProgramOccurrenceRepo
	Registrations  ports.RegistrationRepo
	TicketTypes    ports.TicketTypeRepo
	Participations ports.ProgramParticipationRepo
	Authz          *authz.Service
	Notifier       Notifier
	Tx             database.TxRunner
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// notifyStock publishes the occurrence ID so the SSE relay re-queries availability.
func (o *Operations) notifyStock(ctx context.Context, editionID, occurrenceID uuid.UUID) {
	raw, err := json.Marshal(notify.StockNotification{
		Kind:      notify.KindStock,
		EditionID: editionID,
		ItemIDs:   []uuid.UUID{occurrenceID},
	})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "programs: marshal notifier payload",
			slog.String("channel", channelUniventsChanges),
			telemetry.Err(err))
		return
	}
	err = o.Notifier.Notify(ctx, channelUniventsChanges, string(raw))
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "programs: publish to notifier",
			slog.String("channel", channelUniventsChanges),
			slog.String("payload", string(raw)),
			telemetry.Err(err))
	}
}

// CheckIn marks an attendee present at a checkpoint occurrence. Checkpoints are
// pass-through (no prior registration); re-scanning is idempotent.
func (o *Operations) CheckIn(ctx context.Context, occurrenceID, attendeeID, actorID uuid.UUID) (*models.ProgramParticipation, error) {
	occ, err := o.Occurrences.GetOccurrenceByID(ctx, occurrenceID)
	if err != nil {
		return nil, err
	}

	edition, err := o.Editions.GetByID(ctx, occ.EditionID)
	if err != nil {
		return nil, err
	}
	err = o.Authz.EventFor(ctx, actorID, edition.EventID, models.EventMemberRoleStaff)
	if err != nil {
		return nil, err
	}

	program, err := o.Programs.GetByID(ctx, occ.ProgramID)
	if err != nil {
		return nil, err
	}
	if program.Kind != models.ProgramKindCheckpoint {
		return nil, errs.ErrCheckInNotCheckpoint
	}

	reg, err := o.Registrations.GetActiveByEditionAndAttendee(ctx, occ.EditionID, attendeeID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, errs.ErrTicketRequiredForCheckpoint
		}
		return nil, err
	}
	if reg.Status != models.RegistrationStatusConfirmed {
		return nil, errs.ErrTicketPaymentPending
	}
	err = o.checkProgramAccess(ctx, occ, program, reg, attendeeID)
	if err != nil {
		return nil, err
	}

	return o.Participations.UpsertAttended(ctx, occ.EditionID, occurrenceID, reg.ID)
}

func (o *Operations) CreateOccurrence(ctx context.Context, payload models.CreateProgramOccurrenceInput) (*models.ProgramOccurrence, error) {
	program, err := o.Programs.GetByID(ctx, payload.ProgramID)
	if err != nil {
		return nil, err
	}

	edition, err := o.Editions.GetByID(ctx, program.EditionID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	occurrence := &models.ProgramOccurrence{
		ProgramID:   payload.ProgramID,
		EditionID:   program.EditionID,
		StartsAt:    payload.StartsAt,
		EndsAt:      payload.EndsAt,
		MaxCapacity: payload.MaxCapacity,
	}

	return o.Occurrences.CreateOccurrence(ctx, occurrence)
}

func (o *Operations) createProgram(ctx context.Context, payload models.CreateProgramInput) (*models.Program, error) {
	edition, err := o.Editions.GetByID(ctx, payload.EditionID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	program := &models.Program{
		EditionID:      payload.EditionID,
		Kind:           payload.Kind,
		Name:           payload.Name,
		Description:    payload.Description,
		MinAccessLevel: payload.MinAccessLevel,
		StaffOnly:      payload.StaffOnly,
	}

	return o.Programs.Create(ctx, program)
}

func (o *Operations) deleteOccurrence(ctx context.Context, id uuid.UUID) (*models.ProgramOccurrence, error) {
	existing, err := o.Occurrences.GetOccurrenceByID(ctx, id)
	if err != nil {
		return nil, err
	}

	edition, err := o.Editions.GetByID(ctx, existing.EditionID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	return o.Occurrences.DeleteOccurrence(ctx, id)
}

func (o *Operations) deleteProgram(ctx context.Context, id uuid.UUID) (*models.Program, error) {
	existing, err := o.Programs.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	edition, err := o.Editions.GetByID(ctx, existing.EditionID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	return o.Programs.Delete(ctx, id)
}

// Deregister cancels the caller's occurrence sign-up. Only 'registered' rows
// can be cancelled; attended or no_show rows return ErrRegistrationLocked.
func (o *Operations) Deregister(ctx context.Context, occurrenceID, userID uuid.UUID) (*models.ProgramParticipation, error) {
	occ, err := o.Occurrences.GetOccurrenceByID(ctx, occurrenceID)
	if err != nil {
		return nil, err
	}

	reg, err := o.Registrations.GetActiveByEditionAndAttendee(ctx, occ.EditionID, userID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, errs.ErrNotRegistered
		}
		return nil, err
	}

	part, err := o.Participations.GetActiveByOccurrenceAndRegistration(ctx, occurrenceID, reg.ID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, errs.ErrNotRegistered
		}
		return nil, err
	}

	updated, err := o.Participations.UpdateParticipationStatusIfRegistered(ctx, part.ID, models.ProgramParticipationStatusCancelled)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, errs.ErrRegistrationLocked
	}

	o.notifyStock(ctx, occ.EditionID, occurrenceID)
	return updated, nil
}

func (o *Operations) GetOccurrence(ctx context.Context, occurrenceID uuid.UUID) (*models.ProgramOccurrence, error) {
	occ, err := o.Occurrences.GetOccurrenceByID(ctx, occurrenceID)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.Occurrence(occ.ID), cachetags.ProgramOccurrences(occ.ProgramID), cachetags.EditionOccurrences(occ.EditionID))
	return occ, nil
}

func (o *Operations) GetProgram(ctx context.Context, programID uuid.UUID) (*models.Program, error) {
	program, err := o.Programs.GetByID(ctx, programID)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.Program(program.ID), cachetags.EditionPrograms(program.EditionID))
	return program, nil
}

func (o *Operations) ListProgramOccurrences(ctx context.Context, programID uuid.UUID) ([]models.ProgramOccurrence, error) {
	occurrences, err := o.Occurrences.ListOccurrencesByProgram(ctx, programID)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.ProgramOccurrences(programID))
	return occurrences, nil
}

func (o *Operations) ListOccurrencesByEdition(ctx context.Context, editionID uuid.UUID) ([]models.ProgramOccurrence, error) {
	return o.Occurrences.ListOccurrencesByEdition(ctx, editionID)
}

func (o *Operations) ListProgramsByEdition(ctx context.Context, editionID uuid.UUID) ([]models.Program, error) {
	return o.Programs.ListByEdition(ctx, editionID)
}

// MarkAttended flips any non-cancelled participation to attended (idempotent;
// allows no_show→attended). Cancelled participations return ErrParticipationCancelled.
func (o *Operations) MarkAttended(ctx context.Context, participationID, actorID uuid.UUID) (*models.ProgramParticipation, error) {
	part, err := o.Participations.GetParticipationByID(ctx, participationID)
	if err != nil {
		return nil, err
	}

	edition, err := o.Editions.GetByID(ctx, part.EditionID)
	if err != nil {
		return nil, err
	}
	err = o.Authz.EventFor(ctx, actorID, edition.EventID, models.EventMemberRoleStaff)
	if err != nil {
		return nil, err
	}

	updated, err := o.Participations.UpdateParticipationStatusIfNotCancelled(ctx, participationID, models.ProgramParticipationStatusAttended)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, errs.ErrParticipationCancelled
	}
	return updated, nil
}

// MyParticipations returns the caller's active sign-ups in the edition,
// or (nil, nil) if the caller holds no active registration.
func (o *Operations) MyParticipations(ctx context.Context, editionID, userID uuid.UUID) ([]models.MyParticipation, error) {
	_, err := o.Editions.GetByID(ctx, editionID)
	if err != nil {
		return nil, err
	}

	reg, err := o.Registrations.GetActiveByEditionAndAttendee(ctx, editionID, userID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return o.Participations.ListActiveByEditionAndRegistration(ctx, editionID, reg.ID)
}

func (o *Operations) Participants(ctx context.Context, occurrenceID, actorID uuid.UUID) ([]models.ProgramParticipant, error) {
	occ, err := o.Occurrences.GetOccurrenceByID(ctx, occurrenceID)
	if err != nil {
		return nil, err
	}

	edition, err := o.Editions.GetByID(ctx, occ.EditionID)
	if err != nil {
		return nil, err
	}
	err = o.Authz.EventFor(ctx, actorID, edition.EventID, models.EventMemberRoleStaff)
	if err != nil {
		return nil, err
	}

	return o.Participations.ListByOccurrence(ctx, occurrenceID)
}

func (o *Operations) patchOccurrence(ctx context.Context, payload models.PatchProgramOccurrenceInput) (*models.ProgramOccurrence, error) {
	existing, err := o.Occurrences.GetOccurrenceByID(ctx, payload.OccurrenceID)
	if err != nil {
		return nil, err
	}

	edition, err := o.Editions.GetByID(ctx, existing.EditionID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	occurrence := &models.ProgramOccurrence{
		StartsAt:    payload.StartsAt,
		EndsAt:      payload.EndsAt,
		MaxCapacity: payload.MaxCapacity,
	}

	return o.Occurrences.PatchOccurrence(ctx, payload.OccurrenceID, occurrence)
}

// patchProgram updates the program. Left out, the access level, staff_only and
// the banner keep their values; the description is cleared.
func (o *Operations) patchProgram(ctx context.Context, payload models.PatchProgramInput) (*models.Program, error) {
	existing, err := o.Programs.GetByID(ctx, payload.ProgramID)
	if err != nil {
		return nil, err
	}

	edition, err := o.Editions.GetByID(ctx, existing.EditionID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	staffOnly := existing.StaffOnly
	if payload.StaffOnly != nil {
		staffOnly = *payload.StaffOnly
	}

	program := &models.Program{
		Kind:           payload.Kind,
		Name:           payload.Name,
		Description:    payload.Description,
		MinAccessLevel: payload.MinAccessLevel.Or(existing.MinAccessLevel),
		StaffOnly:      staffOnly,
		BannerURL:      payload.BannerURL.Or(existing.BannerURL),
	}

	return o.Programs.Patch(ctx, payload.ProgramID, program)
}

func (o *Operations) checkEligible(ctx context.Context, occ *models.ProgramOccurrence, userID uuid.UUID) (*models.Registration, *models.Program, error) {
	reg, err := o.Registrations.GetActiveByEditionAndAttendee(ctx, occ.EditionID, userID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, nil, errs.ErrTicketRequiredForActivity
		}
		return nil, nil, err
	}
	if reg.Status != models.RegistrationStatusConfirmed {
		return nil, nil, errs.ErrTicketRequiredForActivity
	}

	program, err := o.Programs.GetByID(ctx, occ.ProgramID)
	if err != nil {
		return nil, nil, err
	}

	err = o.checkProgramAccess(ctx, occ, program, reg, userID)
	if err != nil {
		return nil, nil, err
	}
	return reg, program, nil
}

func (o *Operations) checkProgramAccess(ctx context.Context, occ *models.ProgramOccurrence, program *models.Program, reg *models.Registration, userID uuid.UUID) error {
	if program.StaffOnly {
		edition, err := o.Editions.GetByID(ctx, occ.EditionID)
		if err != nil {
			return err
		}
		err = o.Authz.EventFor(ctx, userID, edition.EventID, models.EventMemberRoleStaff)
		if err != nil {
			return err
		}
	}

	if program.MinAccessLevel != nil {
		ticket, err := o.TicketTypes.GetByID(ctx, reg.TicketTypeID)
		if err != nil {
			return err
		}
		if ticket.AccessLevel < *program.MinAccessLevel {
			return &errs.AccessLevelError{Kind: string(program.Kind)}
		}
	}

	return nil
}

// Register signs the caller up for an activity occurrence, locking the
// occurrence row to prevent overselling capacity, then publishes a stock delta.
func (o *Operations) Register(ctx context.Context, occurrenceID, userID uuid.UUID) (*models.ProgramParticipation, error) {
	occ, err := o.Occurrences.GetOccurrenceByID(ctx, occurrenceID)
	if err != nil {
		return nil, err
	}

	reg, program, err := o.checkEligible(ctx, occ, userID)
	if err != nil {
		return nil, err
	}
	if program.Kind == models.ProgramKindCheckpoint {
		return nil, errs.ErrRegisterForCheckpoint
	}

	var part *models.ProgramParticipation
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		occ, err := o.Occurrences.GetOccurrenceByIDForUpdate(ctx, occurrenceID)
		if err != nil {
			return err
		}

		existing, err := o.Participations.GetActiveByOccurrenceAndRegistration(ctx, occurrenceID, reg.ID)
		if existing != nil {
			return errs.ErrAlreadyRegistered
		}
		if err != nil && !errors.Is(err, database.ErrNotFound) {
			return err
		}

		count, err := o.Participations.CountActiveByOccurrence(ctx, occurrenceID)
		if err != nil {
			return err
		}
		if occ.MaxCapacity != nil && count >= int64(*occ.MaxCapacity) {
			return errs.ErrOccurrenceFull
		}

		part, err = o.Participations.CreateParticipation(ctx, &models.ProgramParticipation{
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

	o.notifyStock(ctx, occ.EditionID, occurrenceID)
	return part, nil
}

func (o *Operations) CreateProgram(ctx context.Context, req models.CreateProgramRequest) (*models.Program, error) {
	staffOnly := false
	if req.StaffOnly != nil {
		staffOnly = *req.StaffOnly
	}
	program, err := o.createProgram(ctx, models.CreateProgramInput{
		EditionID:      req.EditionID,
		Kind:           req.Kind,
		Name:           req.Name,
		Description:    req.Description,
		MinAccessLevel: req.MinAccessLevel,
		StaffOnly:      staffOnly,
	})
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.EditionPrograms(program.EditionID))
	return program, nil
}

func (o *Operations) PatchProgram(ctx context.Context, payload models.PatchProgramInput) (*models.Program, error) {
	program, err := o.patchProgram(ctx, payload)
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.Program(program.ID), cachetags.EditionPrograms(program.EditionID))
	return program, nil
}

func (o *Operations) DeleteProgram(ctx context.Context, programID uuid.UUID) (*models.Program, error) {
	program, err := o.deleteProgram(ctx, programID)
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.Program(program.ID), cachetags.ProgramOccurrences(program.ID), cachetags.EditionPrograms(program.EditionID), cachetags.EditionOccurrences(program.EditionID))
	return program, nil
}

func (o *Operations) ListEditionPrograms(ctx context.Context, editionID uuid.UUID) ([]models.Program, error) {
	programs, err := o.ListProgramsByEdition(ctx, editionID)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.EditionPrograms(editionID))
	return programs, nil
}

func (o *Operations) CreateProgramOccurrence(ctx context.Context, payload models.CreateProgramOccurrenceInput) (*models.ProgramOccurrence, error) {
	occurrence, err := o.CreateOccurrence(ctx, payload)
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.ProgramOccurrences(occurrence.ProgramID), cachetags.EditionOccurrences(occurrence.EditionID))
	return occurrence, nil
}

func (o *Operations) PatchOccurrence(ctx context.Context, payload models.PatchProgramOccurrenceInput) (*models.ProgramOccurrence, error) {
	occurrence, err := o.patchOccurrence(ctx, payload)
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.Occurrence(occurrence.ID), cachetags.ProgramOccurrences(occurrence.ProgramID), cachetags.EditionOccurrences(occurrence.EditionID))
	return occurrence, nil
}

func (o *Operations) DeleteOccurrence(ctx context.Context, occurrenceID uuid.UUID) (*models.ProgramOccurrence, error) {
	occurrence, err := o.deleteOccurrence(ctx, occurrenceID)
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.Occurrence(occurrence.ID), cachetags.ProgramOccurrences(occurrence.ProgramID), cachetags.EditionOccurrences(occurrence.EditionID))
	return occurrence, nil
}

func (o *Operations) ListEditionOccurrences(ctx context.Context, editionID uuid.UUID) ([]models.ProgramOccurrence, error) {
	occurrences, err := o.ListOccurrencesByEdition(ctx, editionID)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.EditionOccurrences(editionID))
	return occurrences, nil
}

func (o *Operations) CheckInOccurrence(ctx context.Context, occurrenceID, attendeeID uuid.UUID) (*models.ProgramParticipation, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	return o.CheckIn(ctx, occurrenceID, attendeeID, ident.Sub.ID)
}

func (o *Operations) RegisterOccurrence(ctx context.Context, occurrenceID uuid.UUID) (*models.ProgramParticipation, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	return o.Register(ctx, occurrenceID, ident.Sub.ID)
}

func (o *Operations) DeregisterOccurrence(ctx context.Context, occurrenceID uuid.UUID) (*models.ProgramParticipation, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	return o.Deregister(ctx, occurrenceID, ident.Sub.ID)
}

func (o *Operations) ListMyParticipations(ctx context.Context, editionID uuid.UUID) ([]models.MyParticipation, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	return o.MyParticipations(ctx, editionID, ident.Sub.ID)
}

func (o *Operations) ListOccurrenceParticipants(ctx context.Context, occurrenceID uuid.UUID) ([]models.ProgramParticipant, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	return o.Participants(ctx, occurrenceID, ident.Sub.ID)
}

func (o *Operations) MarkParticipationAttended(ctx context.Context, participationID uuid.UUID) (*models.ProgramParticipation, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	return o.MarkAttended(ctx, participationID, ident.Sub.ID)
}
