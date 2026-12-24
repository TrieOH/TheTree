package models

import "time"

// Access is what someone can do with a wallet or an organization.
type Access struct {
	Role    OrganizationRole
	Deleted bool
}

// Deletion is what deleting a wallet or an organization erases, and when.
type Deletion struct {
	Wallets  int64 `json:"wallets"`
	Payments int64 `json:"payments"`
	Sellers  int64 `json:"sellers"`
	// OpenPayments and OpenRefunds have to finish first.
	OpenPayments int64 `json:"open_payments"`
	OpenRefunds  int64 `json:"open_refunds"`
	// ErasedAt is when it can't be restored any more.
	ErasedAt time.Time `db:",optional" json:"erased_at"`
}
