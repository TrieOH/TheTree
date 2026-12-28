// Package app starts Payssage: its settings, its features, and the payment
// providers they use.
package app

import (
	"context"
	"time"

	"payssage/gen/errs"
	"payssage/gen/openapi"
	"payssage/internal/features/accounts"
	"payssage/internal/jobs"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/go-chi/chi/v5"
)

// httpTimeout bounds Payssage's outgoing calls: provider APIs and tenant
// webhook deliveries.
const httpTimeout = 15 * time.Second

// Build wires Payssage onto the kit (ADR-0014, ADR-0015).
func Build(cfg Config) backend.BuildFunc {
	return func(_ context.Context, d *backend.Deps, r chi.Router) error {
		err := cfg.ResolveProviders()
		if err != nil {
			return err
		}
		f, err := newFeatures(cfg, d)
		if err != nil {
			return err
		}
		mountFakes(cfg, r, f.sandbox)

		chains, err := d.Chains(f.walletKeys.Primitives(d.IDX.Auth))
		if err != nil {
			return err
		}
		if cfg.LegalAcceptanceRequired {
			err = httpserver.AddGuards(chains, identityx.LegalGuard(errs.ErrLegalAcceptanceOverdue, accounts.OpenPastDeadline...))
			if err != nil {
				return err
			}
		}

		srv := f.server()
		eraser := jobs.NewEraser(jobs.Deps{DB: f.db, Audit: f.audit, Sellers: f.oauth})
		err = d.Jobs.Start(srv, eraser, f.audit)
		if err != nil {
			return err
		}
		r.Get("/providers/{provider}/return", f.oauth.Return)
		// Capture raw body before strict-server decoding so webhook handlers see
		// the exact bytes for signature verification.
		openapi.Mount(r, srv, chains, httpserver.CaptureRawBody("/webhooks/"))
		return nil
	}
}
