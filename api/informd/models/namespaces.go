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
	Name       *string             `json:"name,omitempty" validate:"omitempty,min=1,max=255"`
	ExternalID patch.Field[string] `json:"external_id"    validate:"omitempty,min=1,max=200"`
}

type NamespaceMemberRole string

const (
	NamespaceMemberRoleMember NamespaceMemberRole = "member"
	NamespaceMemberRoleAdmin  NamespaceMemberRole = "admin"
	NamespaceMemberRoleOwner  NamespaceMemberRole = "owner"
)

func (r NamespaceMemberRole) Rank() int {
	switch r {
	case NamespaceMemberRoleMember:
		return 0
	case NamespaceMemberRoleAdmin:
		return 1
	case NamespaceMemberRoleOwner:
		return 2
	default:
		return 0
	}
}

func (r NamespaceMemberRole) String() string { return string(r) }

// @ Membership of a user in a namespace.
type NamespaceMember struct {
	UserID      uuid.UUID           `json:"user_id"`
	NamespaceID uuid.UUID           `json:"namespace_id"`
	Role        NamespaceMemberRole `json:"role"`
	AddedAt     time.Time           `json:"added_at"`
	AddedBy     uuid.UUID           `json:"added_by"`
}

// @ Request body for adding a namespace member.
type AddNamespaceMemberInput struct {
	UserID      uuid.UUID           `json:"user_id" validate:"required"                          example:"3fa85f64-5717-4562-b3fc-2c963f66afa6"`
	Role        NamespaceMemberRole `json:"role"    validate:"required,oneof=member admin owner" example:"member"`
	NamespaceID uuid.UUID           `json:"-"`
}

// @ Request body for removing a namespace member.
type RemoveNamespaceMemberInput struct {
	UserID      uuid.UUID `json:"user_id" validate:"required" example:"3fa85f64-5717-4562-b3fc-2c963f66afa6"`
	NamespaceID uuid.UUID `json:"-"`
}
