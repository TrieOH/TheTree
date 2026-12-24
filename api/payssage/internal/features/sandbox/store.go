// Package sandbox keeps what the online fake MercadoPago remembers, and
// deletes old sandbox data.
package sandbox

import (
	"context"
	"encoding/json"
	"time"

	"payssage/internal/fakes/mercadopago"
	"payssage/internal/sqlc"

	"github.com/TrieOH/ts/kit/database"
)

// keepFor is how long sandbox data stays after it was last used.
const keepFor = 90 * 24 * time.Hour

type Store struct {
	DB *sqlc.DB
	Tx database.TxRunner
}

var _ mercadopago.Store = (*Store)(nil)

func (s *Store) Update(ctx context.Context, seller int64, fn func(*mercadopago.Account) error) error {
	return s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		data, err := s.DB.LockSandboxAccount(ctx, seller)
		if err != nil {
			return err
		}
		var account mercadopago.Account
		err = json.Unmarshal(data, &account)
		if err != nil {
			return err
		}
		err = fn(&account)
		if err != nil {
			return err
		}
		data, err = json.Marshal(account)
		if err != nil {
			return err
		}
		return s.DB.SaveSandboxAccount(ctx, sqlc.SaveSandboxAccountParams{Seller: seller, Data: data})
	})
}

// CleanupJob deletes sandbox payments and made-up sellers nobody has used
// for a while.
const CleanupJob = "sandbox.cleanup"

func (s *Store) Cleanup(ctx context.Context) error {
	before := time.Now().Add(-keepFor)
	err := s.DB.DeleteOldSandboxIntents(ctx, before)
	if err != nil {
		return err
	}
	return s.DB.DeleteOldSandboxAccounts(ctx, before)
}
