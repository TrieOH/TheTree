package models

import (
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/types"
)

// @ An offer to join an organization, a namespace, a group or a form, for
// @ whoever has the email address. Only the ID of what it's for is set.
type Invitation struct {
	ID             uuid.UUID  `json:"id"`
	OrganizationID *uuid.UUID `json:"organization_id"`
	NamespaceID    *uuid.UUID `json:"namespace_id"`
	GroupID        *uuid.UUID `json:"group_id"`
	FormID         *uuid.UUID `json:"form_id"`
	// @ What it's called.
	PlaceName  string           `json:"place_name"`
	Email      string           `json:"email"`
	Role       Role             `json:"role"`
	InvitedBy  uuid.UUID        `json:"invited_by"`
	Status     InvitationStatus `json:"status"`
	ExpiresAt  time.Time        `json:"expires_at"`
	CreatedAt  time.Time        `json:"created_at"`
	AnsweredAt *time.Time       `json:"answered_at"`
}

// Place is what it's for.
func (i *Invitation) Place() Place {
	return Place{OrganizationID: i.OrganizationID, NamespaceID: i.NamespaceID, GroupID: i.GroupID, FormID: i.FormID}
}

type InvitationStatus string

const (
	InvitationPending  InvitationStatus = "pending"
	InvitationAccepted InvitationStatus = "accepted"
	InvitationDeclined InvitationStatus = "declined"
	InvitationRevoked  InvitationStatus = "revoked"
	InvitationExpired  InvitationStatus = "expired"
)

// @ The body of an invitation.
type InviteInput struct {
	Email types.Email `json:"email" validate:"required"                    example:"ana@example.com"`
	Role  Role        `json:"role"  validate:"required,oneof=member admin" example:"member"`
}

// InvitationEmail is the job that sends an invitation.
type InvitationEmail struct {
	InvitationID uuid.UUID `json:"invitation_id"`
}
