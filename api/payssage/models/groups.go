package models

import (
	"time"
	"uuid"
)

// Group is what an app keeps apart inside one wallet, like one event from
// another. ID is the app's own, and grants nothing.
type Group struct {
	WalletID  uuid.UUID `json:"wallet_id"`
	ID        string    `json:"id"`
	Label     string    `json:"label"`
	CreatedAt time.Time `json:"created_at"`
	// Totals has one entry per currency, and is only filled in when one group
	// is read.
	Totals []Totals `db:",optional" json:"totals,omitempty"`
}

// GroupRef names a payment's group. Without a label, the one it has stays.
type GroupRef struct {
	ID    string  `json:"id"    validate:"required,max=200"`
	Label *string `json:"label" validate:"omitempty,max=200"`
}

// Totals are what was paid in one currency, on one side.
type Totals struct {
	Currency         string `json:"currency"`
	Sales            int64  `json:"sales"`
	SalesCents       int64  `json:"sales_cents"`
	Donations        int64  `json:"donations"`
	DonationsCents   int64  `json:"donations_cents"`
	RefundedCents    int64  `json:"refunded_cents"`
	ChargedBackCents int64  `json:"charged_back_cents"`
	// FeeCents is the wallet's cut that was received and not given back.
	FeeCents int64 `json:"fee_cents"`
}
