package models

import (
	"time"
	"uuid"
)

type Organization struct {
	ID        uuid.UUID  `json:"id"`
	OwnerID   uuid.UUID  `json:"owner_id"`
	Name      string     `json:"name"`
	Slug      string     `json:"slug"`
	CreatedAt time.Time  `json:"created_at"`
	DeletedAt *time.Time `json:"deleted_at"`
}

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

type OrganizationMember struct {
	OrganizationID uuid.UUID        `json:"organization_id"`
	MemberID       uuid.UUID        `json:"member_id"`
	Role           OrganizationRole `json:"role"`
	JoinedAt       time.Time        `json:"joined_at"`
}

type CreateOrganizationInput struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type AddOrganizationMemberInput struct {
	ActorEmail     string           `json:"actor_email"`
	Role           OrganizationRole `json:"role"`
	OrganizationID uuid.UUID        `json:"organization_id"`
}

type RemoveOrganizationMemberInput struct {
	ActorEmail     string    `json:"actor_email"`
	OrganizationID uuid.UUID `json:"organization_id"`
}

// Invitation asks whoever has the email address to join an organization.
type Invitation struct {
	ID               uuid.UUID        `json:"id"`
	OrganizationID   uuid.UUID        `json:"organization_id"`
	OrganizationName string           `db:",optional"         json:"organization_name"`
	Email            string           `json:"email"`
	Role             OrganizationRole `json:"role"`
	InvitedBy        uuid.UUID        `json:"invited_by"`
	Status           string           `json:"status"`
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
	OrganizationID *uuid.UUID `json:"organization_id"`
	WalletID       *uuid.UUID `json:"wallet_id"`
	// Name is what is handed over.
	Name string `db:",optional" json:"name"`
	// One of these gets it. For an organization, its owner or an admin accepts.
	ToActorID        *uuid.UUID `json:"to_actor_id"`
	ToOrganizationID *uuid.UUID `json:"to_organization_id"`
	OfferedBy        uuid.UUID  `json:"offered_by"`
	Status           string     `json:"status"`
	ExpiresAt        time.Time  `json:"expires_at"`
	CreatedAt        time.Time  `json:"created_at"`
}

const (
	TransferPending   = "pending"
	TransferAccepted  = "accepted"
	TransferDeclined  = "declined"
	TransferCancelled = "cancelled"
)
