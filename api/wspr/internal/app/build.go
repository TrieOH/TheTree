// Package app wires WSPR's features: Build opens what they
// need and passes each feature's Handlers to newServer.
package app

import (
	"context"

	"wspr/internal/openapi"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/go-chi/chi/v5"
)

func Build(_ context.Context, d *backend.Deps, r chi.Router) error {
	srv := newServer()

	chains, err := d.Chains(httpserver.Primitives{})
	if err != nil {
		return err
	}
	openapi.Mount(r, srv, chains)
	return nil
}
