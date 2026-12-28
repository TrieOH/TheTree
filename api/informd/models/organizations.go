package models

import (
	"time"
	"uuid"
)

// @ Who owns namespaces together: a company, a school, a group of people.
type Organization struct {
	ID        uuid.UUID `json:"id"`
	OwnerID   uuid.UUID `json:"owner_id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	// @ When it was deleted. Null if it wasn't.
	DeletedAt *time.Time `json:"deleted_at"`
}

// @ The body of createOrganization and renameOrganization.
type OrganizationInput struct {
	Name string `json:"name" validate:"required,max=255" example:"TrieOH"`
}
