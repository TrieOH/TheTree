// Package sandbox keeps what the online fake MercadoPago remembers, and
// deletes old sandbox data.
package sandbox

import (
	"context"
	"encoding/json"
	"time"

	"payssage/gen/db"
	"payssage/internal/providers/fakes/mercadopago"

	"github.com/TrieOH/ts/kit/jobs"
)

// keepFor is how long sandbox data stays after it was last used.
const keepFor = 90 * 24 * time.Hour

type Deps struct {
	DB *db.DB
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

var _ mercadopago.Store = (*Operations)(nil)

func (o *Operations) Update(ctx context.Context, seller int64, fn func(*mercadopago.Account) error) error {
	return o.DB.WithTx(ctx, func(ctx context.Context) error {
		data, err := o.DB.LockSandboxAccount(ctx, seller)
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
		return o.DB.SaveSandboxAccount(ctx, db.SaveSandboxAccountParams{Seller: seller, Data: data})
	})
}

func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.Daily("sandbox.cleanup", o.Cleanup)}
}

// Cleanup deletes sandbox payments and made-up sellers nobody has used for a
// while.
func (o *Operations) Cleanup(ctx context.Context) error {
	before := time.Now().Add(-keepFor)
	err := o.DB.DeleteOldSandboxIntents(ctx, before)
	if err != nil {
		return err
	}
	return o.DB.DeleteOldSandboxAccounts(ctx, before)
}
