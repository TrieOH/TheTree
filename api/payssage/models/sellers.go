package models

import (
	"encoding/json"
	"slices"
	"time"
	"uuid"
)

// Seller is a provider account connected to a wallet. It has a connection per
// app: a real one and a sandbox one, and more when the wallet changes its
// collector. This is it as seen from one app.
// @ A provider account that splits transactions.
type Seller struct {
	ID       uuid.UUID `json:"id"`
	WalletID uuid.UUID `json:"wallet_id"`
	Provider string    `json:"provider"`

	// The connection to the app it was read for: empty when there is none.
	// @ The side `provider_user_id` and `revoked_at` are about.
	Sandbox bool `json:"sandbox"`
	// @ The app it's connected through. Null in sandbox on MercadoPago, which needs
	// @ none.
	CollectorID *uuid.UUID `json:"collector_id"`
	// @ Whether the wallet can take payments for this seller now. False
	// @ when it has no connection to the app the wallet uses, on the
	// @ side the wallet is on.
	Connected bool `db:",optional" json:"connected"`
	// @ False while the seller is still signing up at the provider, or was blocked
	// @ there.
	Ready bool `json:"ready"` // false while they sign up at the provider
	// @ What the seller can be paid with. On Stripe, Pix is only there when their own
	// @ account has it.
	Methods []PaymentMethod `json:"methods"`
	// @ The account connected on the side the wallet is on now. Empty when there is
	// @ none.
	ProviderUserID string `json:"provider_user_id"`
	// @ What the provider's card form needs in the browser. Empty on
	// @ sellers who connected before it was kept.
	PublicKey   string          `json:"public_key"` // what the app's card form needs
	Credentials json.RawMessage `json:"-"`          // sealed (internal/seal)
	RevokedAt   *time.Time      `json:"revoked_at"`

	// Paused is a person stopping the seller's new payments, on every side.
	// @ Whether someone paused the seller's new payments.
	Paused bool `json:"paused"`

	CreatedAt time.Time `json:"created_at"`
}

// Derive works out if the seller can take payments.
func (s *Seller) Derive() {
	s.Connected = s.Linked() && s.Ready
	if s.Methods == nil {
		s.Methods = []PaymentMethod{}
	}
}

// Linked reports whether there's a connection at all. A linked seller who
// isn't ready can't take new payments, but old ones can still be read and
// refunded.
func (s *Seller) Linked() bool { return s.ProviderUserID != "" && s.RevokedAt == nil }

// Takes reports whether the seller's account can be paid this way.
func (s *Seller) Takes(method PaymentMethod) bool { return slices.Contains(s.Methods, method) }

func (s *Seller) App() AppKey { return AppKey{Sandbox: s.Sandbox, CollectorID: s.CollectorID} }
