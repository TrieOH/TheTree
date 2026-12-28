package models

import "uuid"

// What jobs are queued with. Their JSON is in the queue, so a field keeps its
// name.

// PaymentCheck looks at a payment again: an open one until it's settled, at the
// latest at its deadline, and a finished one once, to make sure the app was
// told and our cut was paid.
type PaymentCheck struct {
	IntentID uuid.UUID `json:"intent_id"`
}

// RefundCheck asks again about a refund nobody knows the end of.
type RefundCheck struct {
	RefundID uuid.UUID `json:"refund_id"`
}

// WebhookDeliveryJob carries only the delivery ID. The worker fetches
// everything else (delivery, event, endpoint) fresh at execution time —
// job args are not the place to carry secrets or payloads that may be
// stale by the time the job actually runs.
type WebhookDeliveryJob struct {
	DeliveryID uuid.UUID `json:"delivery_id"`
}

// WalletNotice tells the people of a wallet. It is a job, so a payment never
// waits for it or fails with it.
type WalletNotice struct {
	WalletID  uuid.UUID        `json:"wallet_id"`
	About     NotificationKind `json:"about"`
	Reference uuid.UUID        `json:"reference"`
}

// PersonNotice tells one person something.
type PersonNotice struct {
	ActorID   uuid.UUID           `json:"actor_id"`
	About     NotificationKind    `json:"about"`
	Reference uuid.UUID           `json:"reference"`
	Details   NotificationDetails `json:"details"`
	// Again is for what can happen again another day.
	Again bool `json:"again"`
}

type InvitationNotice struct {
	InvitationID uuid.UUID `json:"invitation_id"`
}

type NotificationEmail struct {
	NotificationID uuid.UUID `json:"notification_id"`
}
