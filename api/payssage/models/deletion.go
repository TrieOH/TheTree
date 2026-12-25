package models

import "time"

// Access is what someone can do with a wallet or an organization.
type Access struct {
	Role    OrganizationRole
	Deleted bool
}

// Deletion is what deleting a wallet or an organization erases, and when.
type Deletion struct {
	Wallets int64 `json:"wallets"`
	// @ Real ones. Sandbox payments are erased too.
	Payments int64 `json:"payments"`
	Sellers  int64 `json:"sellers"`
	// OpenPayments and OpenRefunds have to finish first.
	// @ These have to finish, or be cancelled, first.
	OpenPayments int64 `json:"open_payments"`
	// @ These have to finish first.
	OpenRefunds int64 `json:"open_refunds"`
	// @ When it can't be restored any more.
	ErasedAt time.Time `db:",optional" json:"erased_at"`
}
