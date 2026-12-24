package models

import (
	"time"
	"uuid"
)

// WalletKey is what an app uses to reach one wallet. It acts for the wallet,
// not for a person.
type WalletKey struct {
	ID         uuid.UUID  `json:"id"`
	WalletID   uuid.UUID  `json:"wallet_id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	Hash       []byte     `json:"-"`
	CanRefund  bool       `json:"can_refund"`
	CreatedBy  uuid.UUID  `json:"created_by"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
}

// CreatedWalletKey is the only time the key itself is shown.
type CreatedWalletKey struct {
	WalletKey

	Key string `json:"key"`
}
