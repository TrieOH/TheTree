package app

import (
	"context"

	"Informd/internal/authz"
	"Informd/internal/config"
	"Informd/internal/features/fields"
	"Informd/internal/features/forms"
	"Informd/internal/features/namespaces"
	"Informd/internal/features/responses"
	"Informd/internal/features/steps"
	"Informd/internal/openapi"
	"Informd/internal/sqlc"

	"github.com/TrieOH/ts/kit/backend"

	"github.com/go-chi/chi/v5"
)

func Build(cfg config.Config) backend.BuildFunc {
	return func(_ context.Context, d *backend.Deps, r chi.Router) error {
		db := sqlc.NewDB(d.DB)
		az := authz.New(db)

		srv := newServer(
			fields.NewHandlers(fields.New(fields.Deps{DB: db, Authz: az})),
			forms.NewHandlers(forms.New(forms.Deps{DB: db, Authz: az})),
			namespaces.NewHandlers(namespaces.New(namespaces.Deps{DB: db, Authz: az})),
			responses.NewHandlers(responses.New(responses.Deps{DB: db})),
			steps.NewHandlers(steps.New(steps.Deps{DB: db, Authz: az})),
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
