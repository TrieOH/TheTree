package models

import (
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/patch"
)

// @ Where forms live, with their own people. It belongs to a person or to an
// @ organization.
type Namespace struct {
	ID uuid.UUID `json:"id"`
	// @ The person it belongs to. Null when it's an organization's.
	OwnerID *uuid.UUID `json:"owner_id"`
	// @ The organization it belongs to. Null when it's a person's.
	OrganizationID *uuid.UUID `json:"organization_id"`
	// @ Your app's own ID for it. No two of the same owner share one.
	ExternalID *string   `json:"external_id"`
	Name       string    `json:"name"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
	// @ When it was deleted. Null if it wasn't.
	DeletedAt *time.Time `json:"deleted_at"`
}

// @ The body of createNamespace.
type CreateNamespaceInput struct {
	Name string `json:"name" validate:"required,max=255" example:"UENF"`
	// @ The organization it's for. Left out, it's yours.
	OrganizationID *uuid.UUID `json:"organization_id"`
	// @ Your app's own ID for it.
	ExternalID *string `json:"external_id" validate:"omitempty,min=1,max=200" example:"university-12"`
}

// @ The body of updateNamespace. What is left out stays as it is.
type UpdateNamespaceInput struct {
	Name       *string             `json:"name,omitempty"       validate:"omitempty,min=1,max=255"`
	ExternalID patch.Field[string] `json:"external_id,omitzero" validate:"omitempty,min=1,max=200"`
}
