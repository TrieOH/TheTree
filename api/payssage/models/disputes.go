package models

import (
	"time"
	"uuid"
)

type DisputeStatus string

const (
	DisputeStatusOpened DisputeStatus = "opened"
	DisputeStatusWon    DisputeStatus = "won"
	DisputeStatusLost   DisputeStatus = "lost"
)

// Dispute is a buyer asking their bank for the money back. The organizer
// answers it on the provider's own site.
type Dispute struct {
	ID                uuid.UUID     `json:"id"`
	IntentID          uuid.UUID     `json:"intent_id"`
	ProviderDisputeID string        `json:"provider_dispute_id"`
	AmountCents       int64         `json:"amount_cents"`
	Status            DisputeStatus `json:"status"`
	// @ The provider's own word for it.
	Reason string `json:"reason"`
	// @ When the seller has to answer by, if the provider says.
	RespondBy *time.Time `json:"respond_by"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}
