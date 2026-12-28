// Package app starts IdentityX: its settings, its features, and the checks that
// run before their routes.
package app

import (
	"context"
	"fmt"

	"IdentityX/gen/openapi"
	"IdentityX/internal/jobs"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/go-chi/chi/v5"
)

// Build wires IdentityX on the modules main lists (postgres, email, jobs).
// IdentityX issues the tokens, so it builds its own auth primitives rather
// than listing the identityx module. The schema is never migrated here:
// `just migrate identityx` owns it.
func Build(cfg Config) backend.BuildFunc {
	return func(ctx context.Context, d *backend.Deps, r chi.Router) error {
		_, err := Start(ctx, cfg, d, r)
		return err
	}
}

// Start is Build, and gives back the features, for the tests.
func Start(ctx context.Context, cfg Config, d *backend.Deps, r chi.Router) (*Features, error) {
	err := cfg.check()
	if err != nil {
		return nil, err
	}
	p, err := newParts(cfg, d)
	if err != nil {
		return nil, err
	}
	loaded, err := loadStartup(ctx, d.DB, p.keys.SweepBefore())
	if err != nil {
		return nil, err
	}
	// Every scope has keys before the router accepts traffic; the daily
	// keys.rotate keeps them fresh afterwards.
	err = p.keys.Start(ctx, loaded.keys)
	if err != nil {
		return nil, fmt.Errorf("ensure crypto keys: %w", err)
	}

	setup := loaded.setupState(p.db.HasAnyActor)
	f := newFeatures(cfg, d, p, setup)
	err = f.requireWiring()
	if err != nil {
		return nil, err
	}
	err = loaded.apply(ctx, p.audit, f)
	if err != nil {
		return nil, err
	}

	chains, err := f.chains(d, p, setup)
	if err != nil {
		return nil, err
	}
	srv := f.server()
	eraser := jobs.NewEraser(jobs.Deps{DB: p.db, Audit: p.audit, Hasher: p.hasher, Queue: p.queue})
	err = d.Jobs.Start(srv, eraser, p.audit)
	if err != nil {
		return nil, err
	}
	d.KeyProject = f.APIKeys.KeyProject
	openapi.Mount(r, srv, chains)
	return f, nil
}
