package models

import (
	"time"
	"uuid"
)

type NotificationKind string

const (
	NotificationSellerDisconnected NotificationKind = "seller_disconnected"
	NotificationWebhookFailing     NotificationKind = "webhook_failing"
	NotificationDisputeOpened      NotificationKind = "dispute_opened"
	NotificationDisputeLost        NotificationKind = "dispute_lost"
	NotificationHighRefunds        NotificationKind = "high_refunds"
	NotificationInvitation         NotificationKind = "invitation"
	NotificationInvitationAccepted NotificationKind = "invitation_accepted"
	NotificationTransferOffered    NotificationKind = "transfer_offered"
	NotificationTransferAccepted   NotificationKind = "transfer_accepted"
	NotificationDeleted            NotificationKind = "deleted"
	NotificationReplaceKeys        NotificationKind = "replace_keys"
)

// Notification is something one person should know. ReferenceID is what it is
// about: the payment, the seller, the endpoint.
type Notification struct {
	ID      uuid.UUID        `json:"id"`
	ActorID uuid.UUID        `json:"actor_id"`
	Kind    NotificationKind `json:"kind"`
	// @ What it is about - the payment of a dispute, the seller, the webhook
	// @ endpoint, the invitation, the offer, or what was deleted.
	ReferenceID uuid.UUID           `json:"reference_id"`
	Details     NotificationDetails `json:"details"`
	// Occasion tells one time from the next, for things that can happen again.
	Occasion  string     `json:"-"`
	ReadAt    *time.Time `json:"read_at"`
	CreatedAt time.Time  `json:"created_at"`
}

// NotificationDetails is where it happened. Never anything about a buyer.
type NotificationDetails struct {
	WalletID       *uuid.UUID `json:"wallet_id,omitempty"`
	OrganizationID *uuid.UUID `json:"organization_id,omitempty"`
	// Name is that of the wallet, or of the organization.
	Name string `json:"name"`
}

type NotificationList struct {
	Page[Notification]

	UnreadCount int64 `json:"unread_count"`
}

type ListNotificationsInput struct {
	Unread *bool
	Cursor *uuid.UUID
	Limit  *int
}

// RefundRate is how much one seller refunded lately.
type RefundRate struct {
	SellerID       uuid.UUID
	Paid, Refunded int64
}
