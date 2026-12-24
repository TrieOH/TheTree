package webhook_endpoints_test

import (
	"context"
	"testing"
	"uuid"

	"payssage/internal/authz"
	"payssage/internal/features/orgs"
	"payssage/internal/features/wallets"
	"payssage/internal/features/webhook_endpoints"
	"payssage/internal/sqlc"
	"payssage/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/testdb"
)

// Only the wallet's owner and its organization's admins reach its webhook
// endpoints: an endpoint gets every payment event, and holds the secret that
// signs them.
func TestWebhookEndpoints_NeedAnAdmin(t *testing.T) {
	pool := testdb.Postgres(t, "../../../db/migrations")
	ctx := context.Background()
	owner, admin, member := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()

	var orgID, walletID uuid.UUID
	err := pool.QueryRow(ctx, `INSERT INTO organizations (owner_id, name, slug) VALUES ($1, 'o', 'o') RETURNING id`, owner).Scan(&orgID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO org_members (organization_id, member_id, role) VALUES ($1, $2, 'admin'), ($1, $3, 'member')`, orgID, admin, member)
	if err != nil {
		t.Fatal(err)
	}
	err = pool.QueryRow(ctx, `INSERT INTO wallets (owner_id, organization_id, name) VALUES ($1, $2, 'w') RETURNING id`, owner, orgID).Scan(&walletID)
	if err != nil {
		t.Fatal(err)
	}

	q := sqlc.New(pool)
	orgsRepo, walletsRepo := orgs.NewRepo(q), wallets.NewRepo(q)
	endpoints := webhook_endpoints.NewRepo(q)
	ops := webhook_endpoints.New(webhook_endpoints.Deps{Tx: database.NoTx{},
		Endpoints: endpoints, Wallets: walletsRepo, Orgs: orgsRepo, Authz: authz.New(orgsRepo, walletsRepo),
	})

	for name, caller := range map[string]struct {
		id      uuid.UUID
		allowed bool
	}{
		"owner":  {owner, true},
		"admin":  {admin, true},
		"member": {member, false},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := idx.WithIdentity(ctx, &idx.Identity{Sub: idx.Subject{ID: caller.id}})
			existing, err := endpoints.Create(ctx, models.WebhookEndpoint{WalletID: walletID, Name: name, URL: "https://example.com/" + name, Secret: "s"})
			if err != nil {
				t.Fatal(err)
			}

			calls := map[string]func() error{
				"create": func() error {
					_, err := ops.CreateWebhookEndpoint(ctx, models.CreateWebhookEndpointInput{WalletID: walletID, Name: "new-" + name, URL: "https://example.com/new-" + name})
					return err
				},
				"list": func() error { _, err := ops.ListWebhookEndpoints(ctx, walletID); return err },
				"get":  func() error { _, err := ops.GetWebhookEndpoint(ctx, existing.ID); return err },
			}
			for call, run := range calls {
				err := run()
				if (err == nil) != caller.allowed {
					t.Errorf("%s: err = %v, want allowed = %t", call, err, caller.allowed)
				}
			}
			// Last: it removes the endpoint that get reads.
			err = ops.DeleteWebhookEndpoint(ctx, existing.ID)
			if (err == nil) != caller.allowed {
				t.Errorf("delete: err = %v, want allowed = %t", err, caller.allowed)
			}
		})
	}
}
