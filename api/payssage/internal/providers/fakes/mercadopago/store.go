package mercadopago

import (
	"context"
	"slices"
	"sync"

	"payssage/internal/providers/fakes/script"
)

// Account is everything the fake remembers about one made-up seller.
type Account struct {
	Tokens   map[string][]tokenPair // of each app, by client ID: one per connection
	Codes    map[string]bool
	Payments map[int64]*payment
	Keys     map[string]int64 // idempotency key to payment or refund ID
	Used     map[string]bool  // card tokens already used

	hooks []script.Webhook // to send once the account is saved
}

type tokenPair struct{ Access, Refresh string }

// app is the client ID of the app an access token belongs to, or "".
func (a *Account) app(access string) string {
	for clientID, pairs := range a.Tokens {
		if slices.ContainsFunc(pairs, func(p tokenPair) bool { return p.Access == access }) {
			return clientID
		}
	}
	return ""
}

func (a *Account) init() {
	if a.Payments == nil {
		a.Codes, a.Payments, a.Keys = map[string]bool{}, map[int64]*payment{}, map[string]int64{}
		a.Used, a.Tokens = map[string]bool{}, map[string][]tokenPair{}
	}
}

// Store keeps the accounts. Update runs fn with one of them locked, and saves
// what fn changed.
type Store interface {
	Update(ctx context.Context, seller int64, fn func(*Account) error) error
}

// Memory is the Store for tests and test mode: gone with the process.
type Memory struct {
	mu       sync.Mutex
	accounts map[int64]*Account
}

func (m *Memory) Update(_ context.Context, seller int64, fn func(*Account) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.accounts == nil {
		m.accounts = map[int64]*Account{}
	}
	if m.accounts[seller] == nil {
		m.accounts[seller] = &Account{}
	}
	return fn(m.accounts[seller])
}
