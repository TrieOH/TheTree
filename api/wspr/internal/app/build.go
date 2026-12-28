// Package app wires WSPR's features and HTTP routes.
package app

import (
	"context"

	"wspr/gen/db"
	"wspr/gen/openapi"
	"wspr/gen/server"
	"wspr/internal/features/admin"
	"wspr/internal/features/keys"
	"wspr/internal/features/projects"
	"wspr/internal/features/secrets"
	"wspr/internal/rules/authz"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/go-chi/chi/v5"
)

func Build(cfg Config) backend.BuildFunc {
	return func(ctx context.Context, d *backend.Deps, r chi.Router) error {
		vault := secrets.NewVault(cfg.RootKey)
		err := vault.Check(ctx, db.NewDB(d.DB))
		if err != nil {
			return err
		}
		return mount(d, r, vault)
	}
}

func mount(d *backend.Deps, r chi.Router, vault *secrets.Vault) error {
	queries := db.NewDB(d.DB)
	az := authz.New(queries)
	writer := secrets.Writer{DB: queries}
	admins := admin.New(admin.Deps{DB: queries})
	serviceKeys := keys.New(keys.Deps{DB: queries, Authz: az, Writer: writer, Vault: vault})

	srv := server.New(
		admins,
		serviceKeys,
		projects.New(projects.Deps{DB: queries, Authz: az}),
		secrets.New(secrets.Deps{DB: queries, Authz: az, Writer: writer, Vault: vault}),
	)

	auth, err := d.Chains(httpserver.Authenticators{JWT: admins.Authenticate, APIKey: serviceKeys.Authenticate}.Primitives())
	if err != nil {
		return err
	}
	openapi.Mount(r.With(admin.ClientIP), srv, auth)
	return nil
}
