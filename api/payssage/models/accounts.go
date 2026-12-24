package models

import "time"

// Closing is what closing the caller's account does, and what keeps them from
// it.
type Closing struct {
	// Organizations they own have to be handed over or deleted first, and
	// payments and refunds in progress in their own wallets have to finish.
	Organizations     []string `json:"organizations"`
	WalletsInProgress []string `json:"wallets_in_progress"`
	// Wallets go with the account.
	Wallets  []string  `json:"wallets"`
	ErasedAt time.Time `json:"erased_at"`
}
