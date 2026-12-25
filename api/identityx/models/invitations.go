package models

import (
	"github.com/TrieOH/ts/kit/values"

	"time"
	"uuid"
)

type InvitationTargetKind string

const (
	InvitationTargetKindOrganization InvitationTargetKind = "organization"
	InvitationTargetKindProject      InvitationTargetKind = "project"
)

// NotificationKind is the kind of the notification that offers an invitation to
// a target of kind k.
func (k InvitationTargetKind) NotificationKind() string {
	if k == InvitationTargetKindProject {
		return "project_invitation"
	}
	return "org_invitation"
}

type InvitationRole string

const (
	InvitationRoleMember InvitationRole = "member"
	InvitationRoleAdmin  InvitationRole = "admin"
	InvitationRoleOwner  InvitationRole = "owner"
)

type InvitationStatus string

const (
	InvitationStatusPending  InvitationStatus = "pending"
	InvitationStatusAccepted InvitationStatus = "accepted"
	InvitationStatusDeclined InvitationStatus = "declined"
	InvitationStatusExpired  InvitationStatus = "expired"
	InvitationStatusRevoked  InvitationStatus = "revoked"
)

// @ A membership invitation for an organization or project.
type Invitation struct {
	ID             uuid.UUID            `json:"id"`
	TargetKind     InvitationTargetKind `json:"target_kind"`
	OrganizationID *uuid.UUID           `json:"organization_id"`
	ProjectID      *uuid.UUID           `json:"project_id"`
	Email          string               `json:"email"           validate:"email"`
	Role           InvitationRole       `json:"role"`
	InvitedBy      uuid.UUID            `json:"invited_by"`
	Status         InvitationStatus     `json:"status"`
	TokenHash      string               `json:"-"`
	ExpiresAt      time.Time            `json:"expires_at"`
	CreatedAt      time.Time            `json:"created_at"`
	RespondedAt    *time.Time           `json:"responded_at"`
	AcceptedBy     *uuid.UUID           `json:"accepted_by"`
}

// @ Safe public preview of a pending invitation.
type InvitationPreview struct {
	ID            uuid.UUID            `json:"id"`
	TargetKind    InvitationTargetKind `json:"target_kind"`
	TargetName    string               `json:"target_name"`
	TargetPfpURL  *string              `json:"target_pfp_url"`
	Role          InvitationRole       `json:"role"`
	InviterHandle *string              `json:"inviter_handle"`
	InviterPfpURL *string              `json:"inviter_pfp_url"`
	ExpiresAt     time.Time            `json:"expires_at"`
}

// PendingInvitationTarget is the enriched view of a pending invitation used
// when backfilling notifications for a newly verified/registered actor.
type PendingInvitationTarget struct {
	ID             uuid.UUID
	TargetKind     InvitationTargetKind
	OrganizationID *uuid.UUID
	ProjectID      *uuid.UUID
	Email          string
	Role           InvitationRole
	InvitedBy      uuid.UUID
	ExpiresAt      time.Time
	TargetName     string
	TargetPfpURL   *string
}

type ExpiredInvitation struct {
	ID         uuid.UUID
	TargetKind InvitationTargetKind
}

// @ Request body for creating an organization invitation.
type CreateOrganizationInvitationInput struct {
	OrganizationID uuid.UUID      `json:"-"`
	Email          values.Email   `json:"email" validate:"required"`
	Role           InvitationRole `json:"role"  validate:"required,oneof=member admin owner"`
}

type ListOrganizationInvitationsInput struct {
	OrganizationID uuid.UUID
	Status         *InvitationStatus
}

type RevokeOrganizationInvitationInput struct {
	OrganizationID uuid.UUID
	InvitationID   uuid.UUID
}

type ResendOrganizationInvitationInput struct {
	OrganizationID uuid.UUID
	InvitationID   uuid.UUID
}

// @ Request body for creating a project invitation.
type CreateProjectInvitationInput struct {
	ProjectID uuid.UUID      `json:"-"`
	Email     values.Email   `json:"email" validate:"required"`
	Role      InvitationRole `json:"role"  validate:"required,oneof=member admin owner"`
}

type ListProjectInvitationsInput struct {
	ProjectID uuid.UUID
	Status    *InvitationStatus
}

type RevokeProjectInvitationInput struct {
	ProjectID    uuid.UUID
	InvitationID uuid.UUID
}

type ResendProjectInvitationInput struct {
	ProjectID    uuid.UUID
	InvitationID uuid.UUID
}

// @ Request body for accepting an invitation by raw token.
type AcceptInvitationByTokenInput struct {
	Token string `json:"token" validate:"required"`
}
