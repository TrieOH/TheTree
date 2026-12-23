package wallets_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"payssage/errs"
	"payssage/internal/authz"
	"payssage/internal/features/collectors"
	"payssage/internal/features/orgs"
	"payssage/internal/features/wallets"
	"payssage/internal/sqlc"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/testdb"
)

// A wallet only takes a collector of its own account, still connected.
func TestBindCollector(t *testing.T) {
	pool := testdb.Postgres(t, "../../../db/migrations")
	me, someone := uuid.NewV7(), uuid.NewV7()
	ctx := idx.WithIdentity(context.Background(), &idx.Identity{Sub: idx.Subject{ID: me}})

	insert := func(sql string, args ...any) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		err := pool.QueryRow(ctx, sql, args...).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	newOrg := func(slug string) *uuid.UUID {
		t.Helper()
		id := insert(`INSERT INTO organizations (owner_id, name, slug) VALUES ($1, $2, $2) RETURNING id`, me, slug)
		_, err := pool.Exec(ctx, `INSERT INTO org_members (organization_id, member_id, role) VALUES ($1, $2, 'owner')`, id, me)
		if err != nil {
			t.Fatal(err)
		}
		return &id
	}
	newWallet := func(org *uuid.UUID) uuid.UUID {
		t.Helper()
		return insert(`INSERT INTO wallets (owner_id, organization_id, name) VALUES ($1, $2, uuidv7()::text) RETURNING id`, me, org)
	}
	newCollector := func(owner uuid.UUID, org *uuid.UUID, revoked bool) uuid.UUID {
		t.Helper()
		return insert(`
			INSERT INTO collectors (owner_id, organization_id, provider, provider_user_id, credentials, revoked_at)
			VALUES ($1, $2, 'mercadopago', uuidv7()::text, '{}', CASE WHEN $3 THEN NOW() END) RETURNING id`, owner, org, revoked)
	}

	q := sqlc.New(pool)
	orgsRepo, walletsRepo := orgs.NewRepo(q), wallets.NewRepo(q)
	ops := wallets.New(wallets.Deps{
		Wallets: walletsRepo, Orgs: orgsRepo, Collectors: collectors.NewRepo(q), Authz: authz.New(orgsRepo, walletsRepo),
	})
	org, otherOrg := newOrg("one"), newOrg("two")

	for name, c := range map[string]struct {
		walletOrg *uuid.UUID
		collector uuid.UUID
		want      error
	}{
		"own, personal":               {nil, newCollector(me, nil, false), nil},
		"own, organization":           {org, newCollector(someone, org, false), nil},
		"someone else's":              {nil, newCollector(someone, nil, false), errs.ErrCollectorNotFound},
		"another organization's":      {org, newCollector(me, otherOrg, false), errs.ErrCollectorNotFound},
		"personal, on an org wallet":  {org, newCollector(me, nil, false), errs.ErrCollectorNotFound},
		"the org's, on a personal":    {nil, newCollector(me, org, false), errs.ErrCollectorNotFound},
		"disconnected":                {nil, newCollector(me, nil, true), errs.ErrCollectorRevoked},
		"someone else's disconnected": {nil, newCollector(someone, nil, true), errs.ErrCollectorNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			walletID := newWallet(c.walletOrg)
			err := ops.BindCollector(ctx, walletID, c.collector)
			if !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
			wallet, err := walletsRepo.GetByID(ctx, walletID)
			if err != nil {
				t.Fatal(err)
			}
			if (wallet.CollectorID != nil) != (c.want == nil) {
				t.Errorf("collector_id = %v after err = %v", wallet.CollectorID, c.want)
			}
		})
	}

	t.Run("a wallet that has one", func(t *testing.T) {
		walletID, first := newWallet(nil), newCollector(me, nil, false)
		for range 2 { // binding the same one again changes nothing
			err := ops.BindCollector(ctx, walletID, first)
			if err != nil {
				t.Fatal(err)
			}
		}
		err := ops.BindCollector(ctx, walletID, newCollector(me, nil, false))
		if !errors.Is(err, errs.ErrWalletHasCollector) {
			t.Errorf("err = %v, want ErrWalletHasCollector", err)
		}
	})
}
