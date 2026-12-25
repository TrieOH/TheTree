package models

import "time"

// Closing is what closing the caller's account does, and what keeps them from
// it.
type Closing struct {
	// Organizations they own have to be handed over or deleted first, and
	// payments and refunds in progress in their own wallets have to finish.
	// @ Names of the organizations you own. Hand them over or delete them first.
	Organizations []string `json:"organizations"`
	// @ Names of your wallets with payments or refunds that have to finish first.
	WalletsInProgress []string `json:"wallets_in_progress"`
	// Wallets go with the account.
	// @ Names of the wallets that go with your account.
	Wallets  []string  `json:"wallets"`
	ErasedAt time.Time `json:"erased_at"`
}
