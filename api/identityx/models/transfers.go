package models

import (
	"time"
	"uuid"
)

type TransferStatus string

const (
	TransferPending   TransferStatus = "pending"
	TransferAccepted  TransferStatus = "accepted"
	TransferDeclined  TransferStatus = "declined"
	TransferCancelled TransferStatus = "cancelled"
	TransferExpired   TransferStatus = "expired"
)

// OwnershipTransfer is a project, or an organization with its projects,
// offered to a new owner. Exactly one of ProjectID and OrganizationID is set.
type OwnershipTransfer struct {
	ID             uuid.UUID  `json:"id"`
	ProjectID      *uuid.UUID `json:"project_id"`
	OrganizationID *uuid.UUID `json:"organization_id"`
	// ToOrganizationID is where a project goes, nil for the new owner's own
	// account.
	ToOrganizationID *uuid.UUID `json:"to_organization_id"`
	// Name and LogoURL are the project's or the organization's.
	Name        string         `json:"name"`
	LogoURL     *string        `json:"logo_url"`
	FromOwnerID uuid.UUID      `json:"from_owner_id"`
	ToOwnerID   uuid.UUID      `json:"to_owner_id"`
	Status      TransferStatus `json:"status"`
	ExpiresAt   time.Time      `json:"expires_at"`
	CreatedAt   time.Time      `json:"created_at"`
	RespondedAt *time.Time     `json:"responded_at"`
}

// TransferredProject answers a project's transfer: the project as it is now,
// and the transfer that waits for the new owner, nil when it's done.
type TransferredProject struct {
	Project

	PendingTransfer *OwnershipTransfer `json:"pending_transfer"`
}

// TransferredOrganization is TransferredProject for an organization.
type TransferredOrganization struct {
	Organization

	PendingTransfer *OwnershipTransfer `json:"pending_transfer"`
}

// The in-app notifications of a transfer. Their reference is the transfer.
const (
	NotificationTransferOffered  = "ownership_transfer"
	NotificationTransferAccepted = "ownership_transfer_accepted"
	NotificationTransferDeclined = "ownership_transfer_declined"
)
