package models

import (
	"time"
	"uuid"
)

// WalletKey is what an app uses to reach one wallet. It acts for the wallet,
// not for a person.
// @ A key that lets an app use one wallet.
type WalletKey struct {
	ID       uuid.UUID `json:"id"`
	WalletID uuid.UUID `json:"wallet_id"`
	Name     string    `json:"name"`
	// @ The start of the key, to recognize it by.
	Prefix    string `json:"prefix"`
	Hash      []byte `json:"-"`
	CanRefund bool   `json:"can_refund"`
	// @ Who created it. The key doesn't act for them.
	CreatedBy  uuid.UUID  `json:"created_by"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
}

// CreatedWalletKey is the only time the key itself is shown.
// @ A new key. `key` is shown only here.
type CreatedWalletKey struct {
	WalletKey

	// @ The key itself, to send in `X-API-Key`.
	Key string `json:"key"`
}
