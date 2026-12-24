package models

import (
	"encoding/json"
	"time"
	"uuid"
)

// Seller is a provider account connected to a wallet. It has a connection per
// app: a real one and a sandbox one, and more when the wallet changes its
// collector. This is it as seen from one app.
type Seller struct {
	ID       uuid.UUID `json:"id"`
	WalletID uuid.UUID `json:"wallet_id"`
	Provider string    `json:"provider"`

	// The connection to the app it was read for: empty when there is none.
	Sandbox        bool            `json:"sandbox"`
	CollectorID    *uuid.UUID      `json:"collector_id"`
	Connected      bool            `json:"connected"`
	ProviderUserID string          `json:"provider_user_id"`
	PublicKey      string          `json:"public_key"` // what the app's card form needs
	Credentials    json.RawMessage `json:"-"`          // sealed (internal/seal)
	RevokedAt      *time.Time      `json:"revoked_at"`

	CreatedAt time.Time `json:"created_at"`
}

func (s *Seller) App() AppKey { return AppKey{Sandbox: s.Sandbox, CollectorID: s.CollectorID} }
