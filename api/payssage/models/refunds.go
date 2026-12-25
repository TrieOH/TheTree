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
	ID          uuid.UUID `json:"id"`
	IntentID    uuid.UUID `json:"intent_id"`
	AmountCents int64     `json:"amount_cents"`
	// @ The part of the wallet's cut that went back with it.
	FeeCents int64        `json:"fee_cents"`
	Status   RefundStatus `json:"status"`
	Reason   string       `json:"reason"`
	// @ Why it failed.
	Failure string `json:"failure,omitempty"`
	// RequestedByKind is actor, wallet_key or payssage, or provider when it
	// was made on the provider's own site.
	// @ `actor`, `wallet_key` or `payssage`; `provider` for one made on the
	// @ provider's own site; `unknown` for the ones from before this was recorded.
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
	// @ The `id` of the payment's item.
	ItemID   uuid.UUID `json:"item_id"  validate:"required"`
	Quantity int       `json:"quantity" validate:"min=1"`
}

// RefundRequest asks for some items, for an amount, or for everything left.
type RefundRequest struct {
	AmountCents *int64        `json:"amount_cents" validate:"omitempty,gt=0"               example:"2500"`
	Items       *[]RefundItem `json:"items"        validate:"omitempty,min=1,max=500,dive"`
	// @ Why, for your own records.
	Reason *string `json:"reason" validate:"omitempty,max=500" example:"The buyer gave up one ticket"`
	// @ Your own name for this refund. Sending it again returns the same refund.
	IdempotencyKey string `json:"idempotency_key" validate:"required,max=200" example:"order-1234-refund-1"`
}

// ProviderRefund is a refund as the provider lists it.
type ProviderRefund struct {
	ID          string
	AmountCents int64
	FeeCents    int64
}
