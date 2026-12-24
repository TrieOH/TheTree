package models

import (
	"time"
	"uuid"
)

// ReportFilter is what a report is about. It's about one side: real unless
// Sandbox says otherwise.
type ReportFilter struct {
	GroupID *string
	Since   *time.Time
	Until   *time.Time
	Sandbox *bool
}

func (f ReportFilter) OnSandbox() bool { return f.Sandbox != nil && *f.Sandbox }

// SellerReport is what a seller was paid in one currency.
type SellerReport struct {
	Totals

	SellerID uuid.UUID `json:"seller_id"`

	// ProviderFeeCents is what the provider took, and NetCents what the seller
	// keeps after it, the wallet's cut, refunds and lost disputes. Both leave
	// out NetUnknown payments, which the provider hasn't told about yet.
	ProviderFeeCents int64 `json:"provider_fee_cents"`
	NetCents         int64 `json:"net_cents"`
	NetUnknown       int64 `json:"net_unknown"`
	// ToReleaseCents is what the provider still holds.
	ToReleaseCents   int64 `json:"to_release_cents"`
	RefundedPayments int64 `json:"refunded_payments"`
	DisputedPayments int64 `json:"disputed_payments"`
	// The rates are parts of all paid payments, from 0 to 1.
	RefundRate  float64 `db:",optional" json:"refund_rate"`
	DisputeRate float64 `db:",optional" json:"dispute_rate"`
}

// Derive works out the rates. There is always a payment: the row exists.
func (r *SellerReport) Derive() {
	paid := float64(r.Sales + r.Donations)
	r.RefundRate = float64(r.RefundedPayments) / paid
	r.DisputeRate = float64(r.DisputedPayments) / paid
}
