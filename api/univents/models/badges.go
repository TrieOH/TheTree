package models

import (
	"encoding/json"
	"time"
	"uuid"
)

// BadgeTemplateOrigin scopes a badge template. nil means the default scope
// (edition default or per-ticket-type); BadgeTemplateOriginStaff is the
// edition's staff-only design.
// @ Badge template scope. null = default (edition default or per ticket
// @ type); 'staff' = the edition's staff-only design (ticket_type_id is
// @ null). At most one staff template per edition.
type BadgeTemplateOrigin string

const BadgeTemplateOriginStaff BadgeTemplateOrigin = "staff"

// @ A badge design template.
type BadgeTemplate struct {
	ID        uuid.UUID `json:"id"`
	EditionID uuid.UUID `json:"edition_id"`
	// @ Ticket type the badge applies to; null = edition default / staff.
	TicketTypeID *uuid.UUID           `json:"ticket_type_id"`
	Origin       *BadgeTemplateOrigin `json:"origin"`
	Name         string               `json:"name"`
	// @ Opaque design data consumed by the badge renderer.
	DesignData json.RawMessage `json:"design_data"`
	CreatedAt  time.Time       `json:"created_at"`
	UpdatedAt  *time.Time      `json:"updated_at"`
	DeletedAt  *time.Time      `json:"deleted_at"`
}

// @ Request body for badge template creation.
type CreateBadgeTemplateInput struct {
	EditionID    uuid.UUID            `json:"-"`
	TicketTypeID *uuid.UUID           `json:"ticket_type_id"`
	Origin       *BadgeTemplateOrigin `json:"origin"         validate:"omitempty,oneof=staff"`
	Name         string               `json:"name"           validate:"required,max=256"      example:"Standard Badge"`
	DesignData   map[string]any       `json:"design_data"    validate:"required"              example:"{\"background\": \"#1b2a4a\"}"`
}

// UpdateBadgeTemplateInput is the PATCH body: nil fields are left unchanged.
// ticket_type_id and origin are immutable (scope is set at creation and
// changed by delete + create) and cannot be patched.
// @ Request body for badge template update.
type UpdateBadgeTemplateInput struct {
	TemplateID uuid.UUID       `json:"-"`
	Name       *string         `json:"name"        validate:"max=256"                      example:"Standard Badge v2"`
	DesignData *map[string]any `json:"design_data" example:"{\"background\": \"#123456\"}"`
}

type BadgeEmissionOrigin string

const (
	BadgeEmissionOriginParticipant BadgeEmissionOrigin = "participant"
	BadgeEmissionOriginStaff       BadgeEmissionOrigin = "staff"
)

type BadgeEmissionStatus string

const (
	BadgeEmissionStatusActive  BadgeEmissionStatus = "active"
	BadgeEmissionStatusRevoked BadgeEmissionStatus = "revoked"
)

// BadgeEmission is one badge awarded to a person for an edition. The design is
// never stored on the emission — it is derived at read time from the current
// badge_templates of the edition. RegistrationID anchors participant emissions
// (name, ticket, template); staff emissions keep it nil.
// @ One badge awarded to a person for an edition.
type BadgeEmission struct {
	ID             uuid.UUID           `json:"id"`
	EditionID      uuid.UUID           `json:"edition_id"`
	UserID         uuid.UUID           `json:"user_id"`
	Origin         BadgeEmissionOrigin `json:"origin"`
	RegistrationID *uuid.UUID          `json:"registration_id"`
	Status         BadgeEmissionStatus `json:"status"`
	StatusReason   *string             `json:"status_reason"`
	EmailSentAt    *time.Time          `json:"email_sent_at"`
	EmittedAt      time.Time           `json:"emitted_at"`
	UpdatedAt      *time.Time          `json:"updated_at"`
}

// BadgeEmissionView is a read row joining the emission with its edition, event
// and ticket data needed for rendering. Names are deliberately absent — the
// front derives holder names from IdentityX profiles via getActorProfile.
type BadgeEmissionView struct {
	BadgeEmission

	EditionName  string
	EndsAt       time.Time
	EventName    string
	TicketTypeID *uuid.UUID
	TicketName   *string
}

// @ One origin's badges, split into current and past editions.
type BadgeOriginGroup struct {
	Current []BadgeProfileBadge `json:"current"`
	Past    []BadgeProfileBadge `json:"past"`
}

// BadgeProfileGroups is the public profile grouping: two origins, each split
// into current (edition ends_at >= now) and past editions, most current first.
// @ A user's badges grouped by origin.
type BadgeProfileGroups struct {
	Attendant BadgeOriginGroup `json:"attendant"`
	Staff     BadgeOriginGroup `json:"staff"`
}

// @ One badge as shown on a profile, self-contained for the front renderer.
type BadgeProfileBadge struct {
	EmissionID   uuid.UUID           `json:"emission_id"`
	EditionID    uuid.UUID           `json:"edition_id"`
	EditionName  string              `json:"edition_name"`
	EventName    string              `json:"event_name"`
	Origin       BadgeEmissionOrigin `json:"origin"`
	TemplateID   *uuid.UUID          `json:"template_id"`
	TemplateName *string             `json:"template_name"`
	DesignData   json.RawMessage     `json:"design_data"`
	TicketName   *string             `json:"ticket_name"`
	// @ The QR payload (profile URL).
	ActionURL string `json:"action_url"`
}

// @ An emission as browsed by the edition owner.
type BadgeEditionEmission struct {
	ID           uuid.UUID           `json:"id"`
	UserID       uuid.UUID           `json:"user_id"`
	Origin       BadgeEmissionOrigin `json:"origin"`
	Status       BadgeEmissionStatus `json:"status"`
	StatusReason *string             `json:"status_reason"`
	TicketName   *string             `json:"ticket_name"`
	TemplateID   *uuid.UUID          `json:"template_id"`
	TemplateName *string             `json:"template_name"`
	EmittedAt    time.Time           `json:"emitted_at"`
	UpdatedAt    *time.Time          `json:"updated_at"`
}

// @ The per-emission print payload.
type BadgePrintItem struct {
	EmissionID   uuid.UUID           `json:"emission_id"`
	UserID       uuid.UUID           `json:"user_id"`
	Origin       BadgeEmissionOrigin `json:"origin"`
	EventName    string              `json:"event_name"`
	EditionName  string              `json:"edition_name"`
	TicketName   *string             `json:"ticket_name"`
	TemplateID   *uuid.UUID          `json:"template_id"`
	TemplateName *string             `json:"template_name"`
	DesignData   json.RawMessage     `json:"design_data,omitempty"`
	ActionURL    string              `json:"action_url"`
}
