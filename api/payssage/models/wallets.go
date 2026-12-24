package models

import (
	"time"
	"uuid"
)

type Wallet struct {
	ID             uuid.UUID  `json:"id"`
	OwnerID        uuid.UUID  `json:"owner_id"`
	OrganizationID *uuid.UUID `json:"organization_id"`
	Name           string     `json:"name"`
	Sandbox        bool       `json:"sandbox"`
	FeeBps         int        `json:"fee_bps"`
	// DefaultDeadlineMinutes is the deadline of payments that don't bring
	// their own. Nil means none.
	DefaultDeadlineMinutes *int `json:"default_deadline_minutes"`
	// RefundsAllowed is the wallet's yes to apps refunding. The key needs its
	// own.
	RefundsAllowed bool `json:"refunds_allowed"`
	// DonationsAllowed is whether it takes donations, which pay no cut.
	DonationsAllowed bool `json:"donations_allowed"`
	// Notify is who hears about the wallet: "owner", or "admins" too.
	Notify string `json:"notify"`
	// CardAttemptLimit is how many cards can be refused in a day for one order
	// or one buyer.
	CardAttemptLimit int        `json:"card_attempt_limit"`
	CreatedAt        time.Time  `json:"created_at"`
	DeletedAt        *time.Time `json:"deleted_at"`
}

func (w *Wallet) OwnedBy(id uuid.UUID) bool {
	return w.OwnerID == id
}

type CreateWalletInput struct {
	Name           string     `json:"name"`
	OrganizationID *uuid.UUID `json:"organization_id"`
}

// UpdateWalletSettingsInput changes only the settings that are set.
type UpdateWalletSettingsInput struct {
	WalletID               uuid.UUID
	Name                   *string
	FeeBps                 *int
	RefundsAllowed         *bool
	DonationsAllowed       *bool
	Notify                 *string
	CardAttemptLimit       *int
	DefaultDeadlineMinutes *int // 0 turns it off
}

type SetFeeBPSInput struct {
	WalletID uuid.UUID `json:"wallet_id"`
	FeeBps   int       `json:"fee_bps"`
}

// SandboxSwitch is what switching a wallet to its other side would do.
type SandboxSwitch struct {
	Sandbox             bool        `json:"sandbox"`          // the side it would be on
	ChargesForReal      bool        `json:"charges_for_real"` // whether apps would start charging, or stop
	OpenPayments        int64       `json:"open_payments"`
	SellersNotConnected []uuid.UUID `json:"sellers_not_connected"`
}

type SetSandboxInput struct {
	WalletID uuid.UUID `json:"wallet_id"`
	Sandbox  bool      `json:"sandbox"`
}
