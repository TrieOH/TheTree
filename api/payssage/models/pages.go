package models

import (
	"time"
	"uuid"
)

// Page is a part of a list, the newest first.
type Page[T any] struct {
	Items []T `json:"items"`
	// NextCursor asks for the older ones. Nil when there are none.
	// @ Send it as `cursor` for the older ones. Null when there are none.
	NextCursor *uuid.UUID `json:"next_cursor"`
}

const (
	defaultPage = 50
	maxPage     = 200
)

// NewPage reads a page: limit is how many the caller asked for, and read gets
// one more than that, to know if there are others.
func NewPage[T any](limit *int, id func(*T) uuid.UUID, read func(limit int) ([]T, error)) (*Page[T], error) {
	size := defaultPage
	if limit != nil {
		size = min(max(*limit, 1), maxPage)
	}
	items, err := read(size + 1)
	if err != nil {
		return nil, err
	}
	page := &Page[T]{Items: items}
	if len(items) > size {
		page.Items = items[:size]
		page.NextCursor = new(id(&items[size-1]))
	}
	return page, nil
}

type (
	IntentPage   = Page[Intent]
	RefundPage   = Page[Refund]
	DisputePage  = Page[Dispute]
	EventPage    = Page[WebhookEvent]
	DeliveryPage = Page[WebhookDelivery]
)

// IntentFilter narrows a list of payments. What is nil doesn't matter.
type IntentFilter struct {
	Status   *IntentStatus
	GroupID  *string
	SellerID *uuid.UUID
	Method   *PaymentMethod
	Sandbox  *bool
	Donation *bool
	Since    *time.Time
	Until    *time.Time
	Cursor   *uuid.UUID
	Limit    *int
}

// MoneyBackFilter narrows a list of refunds or disputes.
type MoneyBackFilter struct {
	Status   *string
	GroupID  *string
	SellerID *uuid.UUID
	Sandbox  *bool
	Cursor   *uuid.UUID
	Limit    *int
}

// TimelineEntry is one thing that happened to a payment.
type TimelineEntry struct {
	At time.Time `json:"at"`
	// What is created, refund.requested, or the type of an event.
	// @ `created`, `refund.requested`, or the type of an event, like
	// @ `payment.succeeded`.
	What         string  `json:"what"`
	StatusDetail *string `json:"status_detail"`
	// AmountCents and RefundID are about a refund, RequestedBy* who asked.
	// @ The refund's.
	AmountCents *int64     `json:"amount_cents"`
	RefundID    *uuid.UUID `json:"refund_id"`
	// @ Who asked for the refund, as in the refund.
	RequestedByKind string `json:"requested_by_kind,omitempty"`
	RequestedByID   string `json:"requested_by_id,omitempty"`
}
