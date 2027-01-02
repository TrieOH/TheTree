package models

import (
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/patch"
)

// @ A Payssage wallet — ownership unit for intents, sellers, and webhooks.
type Wallet struct {
	ID             uuid.UUID  `json:"id"`
	OwnerID        uuid.UUID  `json:"owner_id"`
	OrganizationID *uuid.UUID `json:"organization_id"`
	Name           string     `json:"name"`
	// @ Whether the wallet operates in sandbox mode.
	Sandbox bool `json:"sandbox"`
	// @ Marketplace fee in basis points (100 bps = 1%).
	FeeBps int `json:"fee_bps"`
	// DefaultDeadlineMinutes is the deadline of payments that don't bring
	// their own. Nil means none.
	// @ The deadline of payments that don't bring their own, in minutes. Null means
	// @ none.
	DefaultDeadlineMinutes *int `json:"default_deadline_minutes"`
	// RefundsAllowed is the wallet's yes to apps refunding. The key needs its
	// own.
	// @ Whether apps may refund. Their key needs to be allowed too.
	RefundsAllowed bool `json:"refunds_allowed"`
	// DonationsAllowed is whether it takes donations, which pay no cut.
	// @ Whether the wallet takes donations.
	DonationsAllowed bool `json:"donations_allowed"`
	// Notify is who hears about the wallet: "owner", or "admins" too.
	// @ Who hears about the wallet, in the app and by email.
	Notify string `json:"notify" validate:"oneof=owner admins"`
	// @ How many cards can be refused in a day for one order or one buyer.
	CardAttemptLimit int       `json:"card_attempt_limit"`
	CreatedAt        time.Time `json:"created_at"`
	// @ When it was deleted. It is erased 30 days later.
	DeletedAt *time.Time `json:"deleted_at"`
}

// @ Request body for wallet creation.
type CreateWalletInput struct {
	Name           string     `json:"name"            validate:"required"                            example:"Main Wallet"`
	OrganizationID *uuid.UUID `json:"organization_id" example:"3fa85f64-5717-4562-b3fc-2c963f66afa6"`
}

// UpdateWalletSettingsInput changes only the settings that are set.
// @ Request body for changing settings. What's left out stays as it is.
type UpdateWalletSettingsInput struct {
	WalletID uuid.UUID `json:"-"`
	Name     *string   `json:"name" validate:"omitempty,min=1,max=100"`
	// @ The wallet's cut of each new payment, in basis points (100 bps = 1%).
	FeeBps *BasisPoints `json:"fee_bps"`
	// @ Whether apps may refund. Off stops every key at once. People
	// @ can still refund.
	RefundsAllowed *bool `json:"refunds_allowed" example:"true"`
	// @ Whether the wallet takes donations. The wallet takes no cut of
	// @ them.
	DonationsAllowed *bool `json:"donations_allowed"`
	// @ Who hears about disputes, disconnected sellers, failing webhooks
	// @ and many refunds: only the `owner`, or the organization's
	// @ `admins` too.
	Notify *string `json:"notify" validate:"omitempty,oneof=owner admins"`
	// @ How many cards can be refused in a day for one order or one
	// @ buyer, before no other is tried.
	CardAttemptLimit *int `json:"card_attempt_limit" validate:"omitempty,min=1,max=15"`
	// @ The deadline of payments that don't bring their own, in
	// @ minutes, up to 30 days. Null or 0 turns it off.
	DefaultDeadlineMinutes patch.Field[int] `json:"default_deadline_minutes,omitzero" validate:"omitempty,min=0,max=43200" example:"10"`
}

// @ Request body for setting a wallet fee.
type SetFeeBPSInput struct {
	WalletID uuid.UUID `json:"-"`
	// @ Fee in basis points (100 bps = 1%).
	FeeBps BasisPoints `json:"fee_bps" example:"100"`
}

// SandboxSwitch is what switching a wallet to its other side would do.
type SandboxSwitch struct {
	// @ The side the wallet would be on.
	Sandbox bool `json:"sandbox"` // the side it would be on
	// @ True when apps would start charging for real, false when they would stop.
	ChargesForReal bool `json:"charges_for_real"` // whether apps would start charging, or stop
	// @ Payments still open. They finish on the side they were made on.
	OpenPayments int64 `json:"open_payments"`
	// @ Sellers with no connection on that side. Their payments are refused until
	// @ they connect.
	SellersNotConnected []uuid.UUID `json:"sellers_not_connected"`
}

// @ Request body for setting sandbox state.
type SetSandboxInput struct {
	WalletID uuid.UUID `json:"-"`
	Sandbox  bool      `json:"sandbox" example:"true"`
}
