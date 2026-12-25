package models

import (
	"github.com/TrieOH/ts/kit/values"

	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/patch"
)

type ProgramKind string

const (
	ProgramKindActivity   ProgramKind = "activity"
	ProgramKindCheckpoint ProgramKind = "checkpoint"
)

// @ A schedule item of an edition.
type Program struct {
	ID          uuid.UUID   `json:"id"`
	EditionID   uuid.UUID   `json:"edition_id"`
	Kind        ProgramKind `json:"kind"`
	Name        string      `json:"name"`
	Description *string     `json:"description"`
	// @ Minimum ticket access level required; null = open to all.
	MinAccessLevel *int       `json:"min_access_level"`
	StaffOnly      bool       `json:"staff_only"`
	BannerURL      *string    `json:"banner_url"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      *time.Time `json:"updated_at"`
	DeletedAt      *time.Time `json:"deleted_at"`
}

// @ A dated session of a program.
type ProgramOccurrence struct {
	ID        uuid.UUID `json:"id"`
	ProgramID uuid.UUID `json:"program_id"`
	EditionID uuid.UUID `json:"edition_id"`
	StartsAt  time.Time `json:"starts_at"`
	EndsAt    time.Time `json:"ends_at"`
	// @ Maximum attendees; null = unlimited.
	MaxCapacity *int       `json:"max_capacity"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   *time.Time `json:"updated_at"`
	DeletedAt   *time.Time `json:"deleted_at"`
}

// @ `registered` = signed up; `attended`/`no_show` = staff marked the
// @ outcome (attended locks the attendee's de-registration);
// @ `cancelled` = dropped out or the purchase was refunded/expired.
type ProgramParticipationStatus string

const (
	ProgramParticipationStatusRegistered ProgramParticipationStatus = "registered"
	ProgramParticipationStatusAttended   ProgramParticipationStatus = "attended"
	ProgramParticipationStatusNoShow     ProgramParticipationStatus = "no_show"
	ProgramParticipationStatusCancelled  ProgramParticipationStatus = "cancelled"
)

// @ One person's sign-up for an occurrence.
type ProgramParticipation struct {
	ID             uuid.UUID                  `json:"id"`
	EditionID      uuid.UUID                  `json:"edition_id"`
	OccurrenceID   uuid.UUID                  `json:"occurrence_id"`
	RegistrationID uuid.UUID                  `json:"registration_id"`
	Status         ProgramParticipationStatus `json:"status"`
	CreatedAt      time.Time                  `json:"created_at"`
	UpdatedAt      *time.Time                 `json:"updated_at"`
}

// MyParticipation is the caller's live activity sign-up in an edition,
// joined with its program and occurrence — the "my activities" read. Only
// active rows (registered/attended/no_show); cancelled rows are history and
// never shown.
// @ The caller's live sign-up joined with its program and occurrence.
type MyParticipation struct {
	ID             uuid.UUID                  `json:"id"`
	EditionID      uuid.UUID                  `json:"edition_id"`
	OccurrenceID   uuid.UUID                  `json:"occurrence_id"`
	RegistrationID uuid.UUID                  `json:"registration_id"`
	Status         ProgramParticipationStatus `json:"status"`
	CreatedAt      time.Time                  `json:"created_at"`
	UpdatedAt      *time.Time                 `json:"updated_at"`

	Program    Program           `json:"program"`
	Occurrence ProgramOccurrence `json:"occurrence"`
}

// ProgramParticipant is one row of the staff attendance surface: a live
// participation with the attendee's identity from their registration.
// AttendeeUserID is nil for accountless recipients (email-only gifted
// tickets) until they claim an account.
// @ One row of the staff attendance surface. `attendee_user_id` is null for
// @ attendees who have no IdentityX account yet (email-only gifted tickets).
type ProgramParticipant struct {
	ID             uuid.UUID                  `json:"id"`
	OccurrenceID   uuid.UUID                  `json:"occurrence_id"`
	RegistrationID uuid.UUID                  `json:"registration_id"`
	Status         ProgramParticipationStatus `json:"status"`
	CreatedAt      time.Time                  `json:"created_at"`
	// @ When the status last changed; null when it never did. An
	// @ `attended` person came in at this time, or at `created_at`
	// @ when it is null.
	UpdatedAt *time.Time `json:"updated_at"`

	AttendeeUserID *uuid.UUID `json:"attendee_user_id"`
	AttendeeEmail  string     `json:"attendee_email"   validate:"email"`
	AttendeeName   string     `json:"attendee_name"`
}

// @ Request body for program creation.
type CreateProgramInput struct {
	EditionID      uuid.UUID    `json:"-"`
	Kind           ProgramKind  `json:"kind"             validate:"required,oneof=activity checkpoint" example:"activity"`
	Name           string       `json:"name"             validate:"required,min=2"                     example:"Opening Keynote"`
	Description    *string      `json:"description"      example:"Welcome and keynote session."`
	MinAccessLevel *AccessLevel `json:"min_access_level" example:"0"`
	StaffOnly      *bool        `json:"staff_only"       example:"false"`
}

// @ Request body for program updates.
type PatchProgramInput struct {
	ProgramID uuid.UUID   `json:"-"`
	Kind      ProgramKind `json:"kind" validate:"required,oneof=activity checkpoint"`
	Name      string      `json:"name" validate:"required,min=2"`
	// Description is cleared when left out: Univents' program form clears it
	// that way. Once the form sends null, make it a patch.Field.
	Description    *string                   `json:"description"`
	MinAccessLevel patch.Field[AccessLevel]  `json:"min_access_level"`
	StaffOnly      *bool                     `json:"staff_only"` // nil keeps it
	BannerURL      patch.Field[values.Image] `json:"banner_url"`
}

// @ Request body for occurrence creation.
type CreateProgramOccurrenceInput struct {
	ProgramID uuid.UUID `json:"-"`
	StartsAt  time.Time `json:"starts_at" validate:"required" example:"2026-05-04T09:00:00Z"`
	EndsAt    time.Time `json:"ends_at"   validate:"required" example:"2026-05-04T10:30:00Z"`
	// @ Null = unlimited.
	MaxCapacity *int `json:"max_capacity" example:"200"`
}

// @ Request body for occurrence updates.
type PatchProgramOccurrenceInput struct {
	OccurrenceID uuid.UUID `json:"-"`
	StartsAt     time.Time `json:"starts_at" validate:"required"`
	EndsAt       time.Time `json:"ends_at"   validate:"required"`
	// MaxCapacity is cleared (unlimited) when left out: Univents' session
	// form clears it that way. Once the form sends null, make it a patch.Field.
	MaxCapacity *int `json:"max_capacity"`
}
