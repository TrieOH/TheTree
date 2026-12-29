package models

import (
	"time"
	"uuid"
)

type NotificationKind string

const (
	NotificationInvitation         NotificationKind = "invitation"
	NotificationInvitationAccepted NotificationKind = "invitation_accepted"
	NotificationTransferOffered    NotificationKind = "transfer_offered"
	NotificationTransferAccepted   NotificationKind = "transfer_accepted"
	NotificationReplaceKeys        NotificationKind = "replace_keys"
	NotificationDeleted            NotificationKind = "deleted"
	NotificationNewResponses       NotificationKind = "new_responses"
	NotificationFormBlocked        NotificationKind = "form_blocked"
	NotificationWebhookFailing     NotificationKind = "webhook_failing"
)

// @ Something you should know.
type Notification struct {
	ID     uuid.UUID        `json:"id"`
	UserID uuid.UUID        `json:"user_id"`
	Kind   NotificationKind `json:"kind"`
	// @ What it's about: the form, the invitation, the webhook, the offer or
	// @ what was deleted.
	ReferenceID uuid.UUID           `json:"reference_id"`
	Details     NotificationDetails `json:"details"`
	// Occasion tells one time from the next, for what can happen again.
	Occasion  string     `json:"-"`
	ReadAt    *time.Time `json:"read_at"`
	CreatedAt time.Time  `json:"created_at"`
}

// @ Never anything about who answered.
type NotificationDetails struct {
	// @ What the form, the webhook or the place is called.
	Name string `json:"name"`
	// @ How many responses, for `new_responses`.
	Count int `json:"count,omitempty"`
	// @ Why, for `form_blocked`.
	Reason string `json:"reason,omitempty"`
}

type NotificationList struct {
	Page[Notification]

	UnreadCount int64 `json:"unread_count"`
}

// NewResponses is how many responses someone's form got.
type NewResponses struct {
	UserID uuid.UUID `json:"user_id"`
	FormID uuid.UUID `json:"form_id"`
	Title  string    `json:"title"`
	Count  int       `json:"count"`
}

// PlaceNotice is the job that tells a place's admins something.
type PlaceNotice struct {
	Notice

	Place Place `json:"place"`
}

// PersonNotice is the job that tells one person something.
type PersonNotice struct {
	Notice

	UserID uuid.UUID `json:"user_id"`
}

// AddressNotice is the job that tells whoever has an email address something,
// with an account or without one.
type AddressNotice struct {
	Notice

	Email string `json:"email"`
}

// Notice is what to tell.
type Notice struct {
	Kind        NotificationKind    `json:"kind"`
	ReferenceID uuid.UUID           `json:"reference_id"`
	Details     NotificationDetails `json:"details"`
	// Occasion is empty for what happens only once.
	Occasion string `json:"occasion"`
}

// NotificationEmail is the job that emails a notification.
type NotificationEmail struct {
	NotificationID uuid.UUID `json:"notification_id"`
}
