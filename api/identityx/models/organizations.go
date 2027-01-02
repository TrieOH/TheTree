package models

import (
	"encoding/json"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/patch"
	"github.com/TrieOH/ts/kit/types"
)

// @ A top-level tenant.
type Organization struct {
	ID uuid.UUID `json:"id"`
	// @ Actor that owns the organization.
	OwnerID uuid.UUID `json:"owner_id" validate:"required"`
	Name    string    `json:"name"     validate:"required,min=3"`
	Slug    string    `json:"slug"     validate:"required,min=2"`
	// @ Organization profile picture URL.
	PfpURL *string `json:"pfp_url"`
	// @ Whether the organization's profile is publicly visible or private to members.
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

// @ Membership of an actor in an organization.
type OrganizationMember struct {
	OrganizationID uuid.UUID        `json:"organization_id"`
	ActorID        uuid.UUID        `json:"actor_id"`
	Role           OrganizationRole `json:"role"`
	Metadata       *json.RawMessage `json:"metadata"`
	JoinedAt       time.Time        `json:"joined_at"`
	// @ Member's email address, if any.
	Email *string `db:",optional" json:"email" validate:"omitempty,email"`
	// @ Member's profile handle, if set.
	Handle *string `db:",optional" json:"handle"`
	// @ Member's profile picture URL, if set.
	PfpURL *string `db:",optional" json:"pfp_url"`
}

// @ Request body for organization creation.
type CreateOrganizationInput struct {
	Name string `json:"name" validate:"required,min=3" example:"TrieOH Labs"`
	Slug Handle `json:"slug" validate:"required"       example:"trieoh-labs"`
	// @ Optional profile picture URL.
	PfpURL *types.Image `json:"pfp_url"`
	// @ Optional initial visibility (defaults to `private`).
	Visibility *ProfileVisibility `json:"visibility"`
}

// @ Request body for updating organization metadata.
type UpdateOrganizationInput struct {
	OrganizationID uuid.UUID                `json:"-"`
	Name           *string                  `json:"name"             validate:"omitempty,min=3"`
	Slug           *Handle                  `json:"slug"`
	Visibility     *ProfileVisibility       `json:"visibility"`
	PfpURL         patch.Field[types.Image] `json:"pfp_url,omitzero"`
}

// @ Request body for updating an organization's profile document.
type UpsertOrganizationProfileInput struct {
	OrganizationID uuid.UUID       `json:"-"`
	PfpURL         *types.Image    `json:"pfp_url"`
	Profile        json.RawMessage `json:"profile" validate:"required"`
}

// @ An organization's profile payload.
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

// @ Summary of an organization the caller belongs to.
type MyOrganization struct {
	ID         uuid.UUID         `json:"id"`
	Name       string            `json:"name"`
	Slug       string            `json:"slug"`
	PfpURL     *string           `json:"pfp_url"`
	Visibility ProfileVisibility `json:"visibility"`
	Role       OrganizationRole  `json:"role"`
}

// @ Request body for removing an organization member.
type RemoveOrganizationMemberInput struct {
	ActorEmail     types.Email `json:"actor_email" validate:"required" example:"user@example.com"`
	OrganizationID uuid.UUID   `json:"-"`
	// @ Also revokes the API keys they made for the services and machines of
	// @ the organization's projects. Default false.
	RevokeAPIKeys *bool `json:"revoke_api_keys"`
}

// @ Request body for updating an organization member's role.
type UpdateOrganizationMemberRoleInput struct {
	OrganizationID uuid.UUID        `json:"-"`
	ActorID        uuid.UUID        `json:"-"`
	Role           OrganizationRole `json:"role" validate:"required,oneof=member admin owner"`
}

// @ Request body for transferring organization ownership.
type TransferOrganizationOwnershipInput struct {
	OrganizationID uuid.UUID `json:"-"`
	NewOwnerID     uuid.UUID `json:"new_owner_id" validate:"required"`
}
