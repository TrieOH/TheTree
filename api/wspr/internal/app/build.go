// Package app wires WSPR's features and HTTP routes.
package app

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"wspr/internal/authz"
	"wspr/internal/config"
	"wspr/internal/envwrite"
	"wspr/internal/features/admin"
	"wspr/internal/features/keys"
	"wspr/internal/features/projects"
	"wspr/internal/features/secrets"
	"wspr/internal/openapi"
	"wspr/internal/seal"
	"wspr/internal/sqlc"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type chains = map[string][]func(http.Handler) http.Handler

func Build(cfg config.Config) backend.BuildFunc {
	return func(ctx context.Context, d *backend.Deps, r chi.Router) error {
		vault := seal.NewVault(cfg.RootKey)
		err := checkRootKey(ctx, sqlc.NewDB(d.DB), vault)
		if err != nil {
			return err
		}
		return mount(r, d.DB, vault, d.Chains)
	}
}

// checkRootKey stops the boot when something stored needs another root key.
// Without it, a wrong key would only show when a service can't start.
func checkRootKey(ctx context.Context, db *sqlc.DB, vault *seal.Vault) error {
	others, err := db.ListOtherRootKeyIDs(ctx, vault.RootKeyID())
	if err != nil {
		return err
	}
	if len(others) > 0 {
		return fmt.Errorf("WSPR_ROOT_KEY is root key %s, but the database has rows encrypted with %s", vault.RootKeyID(), strings.Join(others, ", "))
	}
	return nil
}

// mount serves every route on r. It takes only what it needs of the kit's
// Deps, so tests can serve the same routes.
func mount(r chi.Router, pool *pgxpool.Pool, vault *seal.Vault, resolve func(httpserver.Primitives) (chains, error)) error {
	db := sqlc.NewDB(pool)
	az := authz.New(db)
	tx := database.NewPGXTxRunner(pool)
	writer := envwrite.Writer{DB: db, Tx: tx}
	admins := admin.New(admin.Deps{DB: db, Tx: tx})
	serviceKeys := keys.New(keys.Deps{DB: db, Authz: az, Writer: writer, Vault: vault})

	srv := newServer(
		admin.NewHandlers(admins),
		keys.NewHandlers(serviceKeys),
		projects.NewHandlers(projects.New(projects.Deps{DB: db, Authz: az})),
		secrets.NewHandlers(secrets.New(secrets.Deps{DB: db, Authz: az, Writer: writer, Vault: vault})),
	)

	auth, err := resolve(authenticators(admins, serviceKeys).Primitives())
	if err != nil {
		return err
	}
	openapi.Mount(r.With(admin.ClientIP), srv, auth)
	return nil
}
