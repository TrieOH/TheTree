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
}

// @ The body of createOrganization and renameOrganization.
type OrganizationInput struct {
	Name string `json:"name" validate:"required,max=255" example:"TrieOH"`
}

// @ Members see the organization and what is in it. Admins change everything
// @ but the ownership.
type OrganizationRole string

const (
	OrganizationRoleMember OrganizationRole = "member"
	OrganizationRoleAdmin  OrganizationRole = "admin"
	OrganizationRoleOwner  OrganizationRole = "owner"
)

func (r OrganizationRole) Rank() int {
	switch r {
	case OrganizationRoleMember:
		return 0
	case OrganizationRoleAdmin:
		return 1
	case OrganizationRoleOwner:
		return 2
	default:
		return 0
	}
}

func (r OrganizationRole) String() string { return string(r) }

// @ Someone in an organization.
type OrganizationMember struct {
	OrganizationID uuid.UUID        `json:"organization_id"`
	UserID         uuid.UUID        `json:"user_id"`
	Role           OrganizationRole `json:"role"`
	JoinedAt       time.Time        `json:"joined_at"`
}

// @ The body of setOrganizationMemberRole.
type SetOrganizationMemberRoleInput struct {
	Role OrganizationRole `json:"role" validate:"required,oneof=member admin" example:"admin"`
}
