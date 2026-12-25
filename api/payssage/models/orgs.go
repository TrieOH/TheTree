package models

import (
	"github.com/TrieOH/ts/kit/values"

	"time"
	"uuid"
)

// @ A Payssage organization.
type Organization struct {
	ID        uuid.UUID  `json:"id"`
	OwnerID   uuid.UUID  `json:"owner_id"`
	Name      string     `json:"name"`
	Slug      string     `json:"slug"`
	CreatedAt time.Time  `json:"created_at"`
	DeletedAt *time.Time `json:"deleted_at"`
}

// @ Members see payments. Finance also refunds and reads reports. Admins
// @ change everything but the ownership.
type OrganizationRole string

const (
	OrganizationRoleMember OrganizationRole = "member"
	// OrganizationRoleFinance also refunds and reads reports.
	OrganizationRoleFinance OrganizationRole = "finance"
	OrganizationRoleAdmin   OrganizationRole = "admin"
	OrganizationRoleOwner   OrganizationRole = "owner"
)

func (r OrganizationRole) Rank() int {
	switch r {
	case OrganizationRoleMember:
		return 0
	case OrganizationRoleFinance:
		return 1
	case OrganizationRoleAdmin:
		return 2
	case OrganizationRoleOwner:
		return 3
	default:
		return 0
	}
}

func (r OrganizationRole) String() string { return string(r) }

// @ Membership of an actor in an organization.
type OrganizationMember struct {
	OrganizationID uuid.UUID `json:"organization_id"`
	// @ Actor ID of the member.
	MemberID uuid.UUID        `json:"member_id"`
	Role     OrganizationRole `json:"role"`
	JoinedAt time.Time        `json:"joined_at"`
}

// @ Request body for organization creation.
type CreateOrganizationInput struct {
	Name string      `json:"name" validate:"required" example:"TrieOH Labs"`
	Slug values.Slug `json:"slug" validate:"required" example:"trieoh-labs"`
}

// @ Request body for adding an organization member.
type AddOrganizationMemberInput struct {
	ActorEmail     values.Email     `json:"actor_email" validate:"required"                            example:"user@example.com"`
	Role           OrganizationRole `json:"role"        validate:"required,oneof=member finance admin" example:"member"`
	OrganizationID uuid.UUID        `json:"-"`
}

// @ Request body for removing an organization member.
type RemoveOrganizationMemberInput struct {
	ActorEmail     values.Email `json:"actor_email" validate:"required" example:"user@example.com"`
	OrganizationID uuid.UUID    `json:"-"`
}

// Invitation asks whoever has the email address to join an organization.
type Invitation struct {
	ID               uuid.UUID        `json:"id"`
	OrganizationID   uuid.UUID        `json:"organization_id"`
	OrganizationName string           `db:",optional"         json:"organization_name"`
	Email            string           `json:"email"`
	Role             OrganizationRole `json:"role"`
	InvitedBy        uuid.UUID        `json:"invited_by"`
	Status           string           `json:"status"          validate:"oneof=pending accepted declined revoked expired"`
	ExpiresAt        time.Time        `json:"expires_at"`
	CreatedAt        time.Time        `json:"created_at"`
}

const (
	InvitationPending  = "pending"
	InvitationAccepted = "accepted"
	InvitationDeclined = "declined"
	InvitationRevoked  = "revoked"
)

// Transfer is something its owner offered to someone: an organization to one
// of its members, or a wallet to an organization or a person.
type Transfer struct {
	ID uuid.UUID `json:"id"`
	// One of these is what is handed over.
	// @ The organization that is handed over, or null.
	OrganizationID *uuid.UUID `json:"organization_id"`
	// @ The wallet that is handed over, or null.
	WalletID *uuid.UUID `json:"wallet_id"`
	// Name is what is handed over.
	// @ The name of what is handed over.
	Name string `db:",optional" json:"name"`
	// One of these gets it. For an organization, its owner or an admin accepts.
	ToActorID        *uuid.UUID `json:"to_actor_id"`
	ToOrganizationID *uuid.UUID `json:"to_organization_id"`
	OfferedBy        uuid.UUID  `json:"offered_by"`
	Status           string     `json:"status"             validate:"oneof=pending accepted declined cancelled expired"`
	ExpiresAt        time.Time  `json:"expires_at"`
	CreatedAt        time.Time  `json:"created_at"`
}

const (
	TransferPending   = "pending"
	TransferAccepted  = "accepted"
	TransferDeclined  = "declined"
	TransferCancelled = "cancelled"
)
