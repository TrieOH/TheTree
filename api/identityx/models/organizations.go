package models

import (
	"encoding/json"
	"time"
	"uuid"
)

type Organization struct {
	ID         uuid.UUID         `json:"id"`
	OwnerID    uuid.UUID         `json:"owner_id"   validate:"required"`
	Name       string            `json:"name"       validate:"required,min=3"`
	Slug       string            `json:"slug"       validate:"required,min=2"`
	PfpURL     *string           `json:"pfp_url"`
	Visibility ProfileVisibility `json:"visibility"`
	Metadata   *json.RawMessage  `json:"metadata"`
	CreatedAt  time.Time         `json:"created_at"`
	DeletedAt  *time.Time        `json:"deleted_at"`
}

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

type OrganizationMember struct {
	OrganizationID uuid.UUID        `json:"organization_id"`
	ActorID        uuid.UUID        `json:"actor_id"`
	Role           OrganizationRole `json:"role"`
	Metadata       *json.RawMessage `json:"metadata"`
	JoinedAt       time.Time        `json:"joined_at"`
	Email          *string          `db:",optional"         json:"email"`
	Handle         *string          `db:",optional"         json:"handle"`
	PfpURL         *string          `db:",optional"         json:"pfp_url"`
}

type CreateOrganizationInput struct {
	Name       string             `json:"name"`
	Slug       string             `json:"slug"`
	PfpURL     *string            `json:"pfp_url"`
	Visibility *ProfileVisibility `json:"visibility"`
}

type UpdateOrganizationInput struct {
	OrganizationID uuid.UUID          `json:"organization_id"`
	Name           *string            `json:"name"`
	Slug           *string            `json:"slug"`
	Visibility     *ProfileVisibility `json:"visibility"`
	PfpURL         *string            `json:"pfp_url"`
}

type UpsertOrganizationProfileInput struct {
	OrganizationID uuid.UUID       `json:"organization_id"`
	PfpURL         *string         `json:"pfp_url"`
	Profile        json.RawMessage `json:"profile"`
}

type OrganizationProfile struct {
	OrganizationID uuid.UUID         `json:"organization_id"`
	Handle         *string           `json:"handle"`
	PfpURL         *string           `json:"pfp_url"`
	Visibility     ProfileVisibility `json:"visibility"`
	Profile        json.RawMessage   `json:"profile"`
	SchemaVersion  int               `json:"schema_version"`
	Outdated       bool              `json:"outdated"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

type MyOrganization struct {
	ID         uuid.UUID         `json:"id"`
	Name       string            `json:"name"`
	Slug       string            `json:"slug"`
	PfpURL     *string           `json:"pfp_url"`
	Visibility ProfileVisibility `json:"visibility"`
	Role       OrganizationRole  `json:"role"`
}

type RemoveOrganizationMemberInput struct {
	ActorEmail     string    `json:"actor_email"`
	OrganizationID uuid.UUID `json:"organization_id"`
}

type UpdateOrganizationMemberRoleInput struct {
	OrganizationID uuid.UUID        `json:"organization_id"`
	ActorID        uuid.UUID        `json:"actor_id"`
	Role           OrganizationRole `json:"role"`
}

type TransferOrganizationOwnershipInput struct {
	OrganizationID uuid.UUID `json:"organization_id"`
	NewOwnerID     uuid.UUID `json:"new_owner_id"`
}
