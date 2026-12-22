// Package app wires WSPR's features: Build opens what they
// need and passes each feature's Handlers to newServer.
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
	"wspr/ports"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// chains is each operation's auth middlewares, by operation ID.
type chains = map[string][]func(http.Handler) http.Handler

func Build(cfg config.Config) backend.BuildFunc {
	return func(ctx context.Context, d *backend.Deps, r chi.Router) error {
		vault := seal.NewVault(cfg.RootKey)
		err := checkRootKey(ctx, secrets.NewRepo(sqlc.New(d.DB)), vault)
		if err != nil {
			return err
		}
		return mount(r, d.DB, vault, d.Chains)
	}
}

// checkRootKey stops the boot when something stored needs another root key.
// Without it, a wrong key would only show when a service can't start.
func checkRootKey(ctx context.Context, stored ports.SecretRepo, vault *seal.Vault) error {
	others, err := stored.OtherRootKeyIDs(ctx, vault.RootKeyID())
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
	q := sqlc.New(pool)
	projectsRepo := projects.NewRepo(q)
	az := authz.New(projectsRepo)
	tx := database.NewPGXTxRunner(pool)
	writer := envwrite.Writer{Projects: projectsRepo, Tx: tx}
	admins := admin.New(admin.Deps{Admin: admin.NewRepo(q), Tx: tx})
	serviceKeys := keys.New(keys.Deps{Keys: keys.NewRepo(q), Authz: az, Writer: writer, Vault: vault})

	srv := newServer(
		admin.NewHandlers(admins),
		keys.NewHandlers(serviceKeys),
		projects.NewHandlers(projects.New(projects.Deps{Projects: projectsRepo, Authz: az})),
		secrets.NewHandlers(secrets.New(secrets.Deps{Secrets: secrets.NewRepo(q), Authz: az, Writer: writer, Vault: vault})),
	)

	auth, err := resolve(authenticators(admins, serviceKeys).Primitives())
	if err != nil {
		return err
	}
	openapi.Mount(r.With(admin.ClientIP), srv, auth)
	return nil
}
