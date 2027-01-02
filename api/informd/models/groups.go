package models

import (
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/patch"
)

// @ A part of a namespace with its own forms, like one event of a university.
type Group struct {
	ID          uuid.UUID `json:"id"`
	NamespaceID uuid.UUID `json:"namespace_id"`
	// @ Your app's own ID for it. No two groups of a namespace share one.
	ExternalID *string `json:"external_id"`
	// @ Names can repeat.
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	// @ When it was deleted. Null if it wasn't.
	DeletedAt *time.Time `json:"deleted_at"`
}

// @ The body of createGroup.
type CreateGroupInput struct {
	Name string `json:"name" validate:"required,max=255" example:"SECOMP"`
	// @ Your app's own ID for it.
	ExternalID *string `json:"external_id" validate:"omitempty,min=1,max=200" example:"event-34"`
}

// @ The body of updateGroup. What is left out stays as it is.
type UpdateGroupInput struct {
	Name       *string             `json:"name,omitempty"       validate:"omitempty,min=1,max=255"`
	ExternalID patch.Field[string] `json:"external_id,omitzero" validate:"omitempty,min=1,max=200"`
}

// @ The body of moveGroup.
type MoveGroupInput struct {
	NamespaceID uuid.UUID `json:"namespace_id" validate:"required"`
}
