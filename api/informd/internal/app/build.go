package app

import (
	"Informd/gen/server"
	"context"

	"Informd/gen/db"
	"Informd/gen/openapi"
	"Informd/internal/authz"
	"Informd/internal/config"
	"Informd/internal/features/fields"
	"Informd/internal/features/forms"
	"Informd/internal/features/namespaces"
	"Informd/internal/features/responses"
	"Informd/internal/features/steps"

	"github.com/TrieOH/ts/kit/backend"

	"github.com/go-chi/chi/v5"
)

func Build(cfg config.Config) backend.BuildFunc {
	return func(_ context.Context, d *backend.Deps, r chi.Router) error {
		queries := db.NewDB(d.DB)
		az := authz.New(queries)

		srv := server.New(
			fields.New(fields.Deps{DB: queries, Authz: az}),
			forms.New(forms.Deps{DB: queries, Authz: az}),
			namespaces.New(namespaces.Deps{DB: queries, Authz: az}),
			responses.New(responses.Deps{DB: queries}),
			steps.New(steps.Deps{DB: queries, Authz: az}),
		)

		chains, err := d.Chains(d.IDX.Auth)
		if err != nil {
			return err
		}
		err = guardLegal(chains, cfg.LegalAcceptanceRequired)
		if err != nil {
			return err
		}
		openapi.Mount(r, srv, chains)
		return nil
	}
}
