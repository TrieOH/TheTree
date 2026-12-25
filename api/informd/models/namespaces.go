package models

import (
	"time"
	"uuid"
)

// @ A tenant grouping for forms.
type Namespace struct {
	ID        uuid.UUID `json:"id"`
	OwnerID   uuid.UUID `json:"owner_id"   validate:"required"`
	Name      string    `json:"name"       validate:"required"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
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
