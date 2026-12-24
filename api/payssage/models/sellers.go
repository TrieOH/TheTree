package models

import (
	"encoding/json"
	"time"
	"uuid"
)

// Seller is a provider account connected to a wallet. It has a real
// connection and a sandbox one, under the same ID. This is it as seen from
// one of the two sides.
type Seller struct {
	ID       uuid.UUID `json:"id"`
	WalletID uuid.UUID `json:"wallet_id"`
	Provider string    `json:"provider"`

	// The connection of the side it was read for: empty when it has none.
	Sandbox        bool            `json:"sandbox"`
	ProviderUserID string          `json:"provider_user_id"`
	Credentials    json.RawMessage `json:"-"` // sealed (internal/seal)
	RevokedAt      *time.Time      `json:"revoked_at"`

	ConnectedLive    bool      `json:"connected_live"`
	ConnectedSandbox bool      `json:"connected_sandbox"`
	CreatedAt        time.Time `json:"created_at"`
}

// Connected reports whether the seller can be used on the side it was read
// for.
func (s *Seller) Connected() bool {
	if s.Sandbox {
		return s.ConnectedSandbox
	}
	return s.ConnectedLive
}
