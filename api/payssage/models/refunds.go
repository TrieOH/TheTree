package models

import (
	"time"
	"uuid"
)

type RefundStatus string

const (
	RefundStatusPending   RefundStatus = "pending" // asked for, and the provider hasn't confirmed
	RefundStatusSucceeded RefundStatus = "succeeded"
	RefundStatusFailed    RefundStatus = "failed"
)

// Refund is money given back from a payment. FeeCents is the part of our cut
// that went back with it.
type Refund struct {
	ID          uuid.UUID    `json:"id"`
	IntentID    uuid.UUID    `json:"intent_id"`
	AmountCents int64        `json:"amount_cents"`
	FeeCents    int64        `json:"fee_cents"`
	Status      RefundStatus `json:"status"`
	Reason      string       `json:"reason"`
	Failure     string       `json:"failure,omitempty"`
	// RequestedByKind is actor, wallet_key or payssage, or provider when it
	// was made on the provider's own site.
	RequestedByKind  string       `json:"requested_by_kind"`
	RequestedByID    string       `json:"requested_by_id"`
	IdempotencyKey   *string      `json:"-"`
	ProviderRefundID *string      `json:"provider_refund_id"`
	Items            []RefundItem `db:",optional"            json:"items"`
	CreatedAt        time.Time    `json:"created_at"`
	UpdatedAt        time.Time    `json:"updated_at"`
}

// Derive makes a refund of no particular items say so with an empty list.
func (r *Refund) Derive() { r.Items = []RefundItem{} }

type RefundItem struct {
	ItemID   uuid.UUID `json:"item_id"  validate:"required"`
	Quantity int       `json:"quantity" validate:"min=1"`
}

// RefundRequest asks for some items, for an amount, or for everything left.
type RefundRequest struct {
	AmountCents    *int64
	Items          *[]RefundItem
	Reason         *string
	IdempotencyKey string
}

// ProviderRefund is a refund as the provider lists it.
type ProviderRefund struct {
	ID          string
	AmountCents int64
	FeeCents    int64
}
