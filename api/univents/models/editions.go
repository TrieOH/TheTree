package models

import (
	"time"
	"uuid"
)

type Edition struct {
	ID      uuid.UUID `json:"id"`
	EventID uuid.UUID `json:"event_id"`

	Name        string  `json:"name"`
	Slug        string  `json:"slug"`
	Tagline     *string `json:"tagline"`
	Description *string `json:"description"`
	IsDraft     bool    `json:"is_draft"`

	RegistrationOpensAt *time.Time `json:"registration_opens_at"`
	StartsAt            time.Time  `json:"starts_at"`
	EndsAt              time.Time  `json:"ends_at"`

	LocationName    *string `json:"location_name"`
	LocationAddress *string `json:"location_description"`

	LogoURL      *string `json:"logo_url"`
	BannerURL    *string `json:"banner_url"`
	ContactEmail *string `json:"contact_email"`

	CreatedBy uuid.UUID  `json:"created_by"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt *time.Time `json:"updated_at"`
	DeletedAt *time.Time `json:"deleted_at"`
}

type CreateEditionInput struct {
	EventID  uuid.UUID `json:"event_id"`
	Name     string
	Slug     string
	StartsAt time.Time
	EndsAt   time.Time
}

type PatchEditionInput struct {
	EditionID           uuid.UUID
	Name                string
	Slug                string
	Tagline             PatchField[string]
	Description         PatchField[string]
	RegistrationOpensAt PatchField[time.Time]
	StartsAt            time.Time
	EndsAt              time.Time
	LocationName        PatchField[string]
	LocationDescription PatchField[string]
	LogoURL             PatchField[string]
	BannerURL           PatchField[string]
	ContactEmail        PatchField[string]
}
