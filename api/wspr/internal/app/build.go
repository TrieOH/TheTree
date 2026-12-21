// Package app wires WSPR's features: Build opens what they
// need and passes each feature's Handlers to newServer.
package app

import (
	"context"
	"net/http"

	"wspr/internal/authz"
	"wspr/internal/features/admin"
	"wspr/internal/features/projects"
	"wspr/internal/openapi"
	"wspr/internal/sqlc"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// chains is each operation's auth middlewares, by operation ID.
type chains = map[string][]func(http.Handler) http.Handler

func Build(_ context.Context, d *backend.Deps, r chi.Router) error {
	return mount(r, d.DB, d.Chains)
}

// mount serves every route on r. It takes only what it needs of the kit's
// Deps, so tests can serve the same routes.
func mount(r chi.Router, pool *pgxpool.Pool, resolve func(httpserver.Primitives) (chains, error)) error {
	q := sqlc.New(pool)
	projectsRepo := projects.NewRepo(q)
	az := authz.New(projectsRepo)
	admins := admin.New(admin.Deps{Admin: admin.NewRepo(q), Tx: database.NewPGXTxRunner(pool)})

	srv := newServer(
		admin.NewHandlers(admins),
		projects.NewHandlers(projects.New(projects.Deps{Projects: projectsRepo, Authz: az})),
	)

	auth, err := resolve(authenticators(admins).Primitives())
	if err != nil {
		return err
	}
	openapi.Mount(r.With(admin.ClientIP), srv, auth)
	return nil
}
