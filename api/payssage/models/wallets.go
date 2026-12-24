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
	CollectorID    *uuid.UUID `json:"collector_id"`
	// DefaultDeadlineMinutes is the deadline of payments that don't bring
	// their own. Nil means none.
	DefaultDeadlineMinutes *int      `json:"default_deadline_minutes"`
	CreatedAt              time.Time `json:"created_at"`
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
	DefaultDeadlineMinutes *int // 0 turns it off
}

type SetFeeBPSInput struct {
	WalletID uuid.UUID `json:"wallet_id"`
	FeeBps   int       `json:"fee_bps"`
}

type SetSandboxInput struct {
	WalletID uuid.UUID `json:"wallet_id"`
	Sandbox  bool      `json:"sandbox"`
}
