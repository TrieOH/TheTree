package models

import (
	"time"
	"uuid"
)

// Group is what an app keeps apart inside one wallet, like one event from
// another. ID is the app's own, and grants nothing.
type Group struct {
	WalletID uuid.UUID `json:"wallet_id"`
	// @ Your own ID for the group. It grants nothing.
	ID string `json:"id"`
	// @ A name for people to read. It can repeat or change.
	Label     string    `json:"label"`
	CreatedAt time.Time `json:"created_at"`
	// Totals has one entry per currency, and is only filled in when one group
	// is read.
	// @ What was paid, per currency. Only when a single group is read.
	Totals []Totals `db:",optional" json:"totals,omitempty"`
}

// GroupRef names a payment's group. Without a label, the one it has stays.
// @ What the payment belongs to, like an event. It's created if the
// @ wallet doesn't have it yet.
type GroupRef struct {
	// @ Your own ID for it, unique inside the wallet.
	ID string `json:"id" validate:"required,max=200"`
	// @ A name for people to read. Left out, the one it has stays.
	Label *string `json:"label" validate:"omitempty,max=200"`
}

// Totals are what was paid in one currency, on one side.
type Totals struct {
	Currency string `json:"currency"`
	// @ How many sales were paid, refunded ones included.
	Sales int64 `json:"sales"`
	// @ What they add up to, before any fee.
	SalesCents int64 `json:"sales_cents"`
	// @ How many donations.
	Donations int64 `json:"donations"`
	// @ What they add up to.
	DonationsCents int64 `json:"donations_cents"`
	// @ What was given back, of sales and donations.
	RefundedCents int64 `json:"refunded_cents"`
	// @ What was lost in disputes.
	ChargedBackCents int64 `json:"charged_back_cents"`
	// @ The wallet's cut that was received and not given back.
	FeeCents int64 `json:"fee_cents"`
}
