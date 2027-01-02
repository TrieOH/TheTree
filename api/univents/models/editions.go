package models

import (
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/patch"
	"github.com/TrieOH/ts/kit/types"
)

// @ One run of an event.
type Edition struct {
	ID      uuid.UUID `json:"id"`
	EventID uuid.UUID `json:"event_id"`

	Name        string  `db:"edition_name"  json:"name"`
	Slug        string  `json:"slug"`
	Tagline     *string `json:"tagline"`
	Description *string `json:"description"`
	// @ Whether the edition is unpublished.
	IsDraft bool `json:"is_draft"`

	RegistrationOpensAt *time.Time `json:"registration_opens_at"`
	StartsAt            time.Time  `json:"starts_at"`
	EndsAt              time.Time  `json:"ends_at"`

	LocationName *string `json:"location_name"`
	// @ Venue address.
	LocationAddress *string `json:"location_description"`

	LogoURL      *string `json:"logo_url"`
	BannerURL    *string `json:"banner_url"`
	ContactEmail *string `json:"contact_email" validate:"omitempty,email"`

	CreatedBy uuid.UUID  `json:"created_by"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt *time.Time `json:"updated_at"`
	DeletedAt *time.Time `json:"deleted_at"`
}

// @ Request body for edition creation.
type CreateEditionInput struct {
	EventID  uuid.UUID `json:"-"`
	Name     string    `json:"name"      validate:"required,min=2" example:"TrieOH Dev Conf 2026"`
	Slug     Slug      `json:"slug"      validate:"required"       example:"2026"`
	StartsAt time.Time `json:"starts_at" validate:"required"       example:"2026-05-04T09:00:00Z"`
	EndsAt   time.Time `json:"ends_at"   validate:"required"       example:"2026-05-06T18:00:00Z"`
}

// @ Request body for edition updates.
type PatchEditionInput struct {
	EditionID           uuid.UUID                `json:"-"`
	Name                *string                  `json:"name,omitempty"                 validate:"omitempty,min=2"`
	Slug                *Slug                    `json:"slug,omitempty"`
	Tagline             patch.Field[string]      `json:"tagline,omitzero"`
	Description         patch.Field[string]      `json:"description,omitzero"`
	RegistrationOpensAt patch.Field[time.Time]   `json:"registration_opens_at,omitzero"`
	StartsAt            *time.Time               `json:"starts_at,omitempty"`
	EndsAt              *time.Time               `json:"ends_at,omitempty"`
	LocationName        patch.Field[string]      `json:"location_name,omitzero"`
	LocationDescription patch.Field[string]      `json:"location_description,omitzero"`
	LogoURL             patch.Field[types.Image] `json:"logo_url,omitzero"`
	BannerURL           patch.Field[types.Image] `json:"banner_url,omitzero"`
	ContactEmail        patch.Field[types.Email] `json:"contact_email,omitzero"`
}
