// Package app wires Wspr's features: Build opens what they
// need and passes each feature's Handlers to newServer.
package app

import (
	"context"
	"errors"
	"strings"

	"wspr/errs"
	"wspr/internal/authctx"
	"wspr/internal/config"
	"wspr/internal/edge"
	"wspr/internal/features/admin"
	"wspr/internal/features/keys"
	"wspr/internal/features/projects"
	"wspr/internal/features/secrets"
	"wspr/internal/idxauth"
	"wspr/internal/openapi"
	"wspr/internal/sqlc"
	"wspr/internal/wsprcrypto"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

func Build(cfg config.Config) backend.BuildFunc {
	return func(_ context.Context, d *backend.Deps, r chi.Router) error {
		rootKey, err := wsprcrypto.ParseRootKey(cfg.RootKey)
		if err != nil {
			return err
		}
		edgeClient := edge.New(cfg.EdgeURL, cfg.EdgeSecret)
		q := sqlc.New(d.DB)
		idxVerifier := idxauth.NewVerifier(q)

		srv := newServer(
			admin.NewHandlers(admin.New(admin.Deps{Admin: admin.NewRepo(q), Q: q, RootKey: rootKey})),
			keys.NewHandlers(keys.New(keys.Deps{Keys: keys.NewRepo(q), Q: q, Tx: d.Tx, Edge: edgeClient, RootKey: rootKey})),
			projects.NewHandlers(projects.New(projects.Deps{Projects: projects.NewRepo(q), Q: q})),
			secrets.NewHandlers(secrets.New(secrets.Deps{Secrets: secrets.NewRepo(q), Q: q, Tx: d.Tx, Edge: edgeClient, RootKey: rootKey})),
		)

		auth := httpserver.Authenticators{
			JWT: func(ctx context.Context, token string) (context.Context, error) {
				if strings.HasPrefix(token, "wspr_adm_") {
					sess, err := q.GetAdminSessionByHash(ctx, wsprcrypto.HashSessionToken(token))
					if err != nil {
						if errors.Is(err, pgx.ErrNoRows) {
							return nil, errs.ErrInvalidSession
						}
						return nil, err
					}
					return authctx.WithCaller(ctx, authctx.Caller{
						Kind:          authctx.KindAdmin,
						AdminID:       sess.AdminID,
						Email:         sess.Email,
						EmailVerified: true,
					}), nil
				}
				caller, err := idxVerifier.Verify(ctx, token)
				if err != nil {
					return nil, err
				}
				return authctx.WithCaller(ctx, caller), nil
			},
			APIKey: func(ctx context.Context, rawKey string) (context.Context, error) {
				lookupHash, _, err := wsprcrypto.DeriveServiceKey(rawKey)
				if err != nil {
					return nil, errs.ErrInvalidServiceKey
				}
				k, err := q.GetKeyByLookupHash(ctx, lookupHash)
				if err != nil || k.RevokedAt != nil {
					return nil, errs.ErrInvalidServiceKey
				}
				return authctx.WithCaller(ctx, authctx.Caller{
					Kind:          authctx.KindServiceKey,
					ServiceKeyID:  k.ID,
					EnvironmentID: k.EnvironmentID,
					LookupHash:    k.LookupHash,
				}), nil
			},
		}

		chains, err := d.Chains(auth.Primitives())
		if err != nil {
			return err
		}
		openapi.Mount(r, srv, chains)
		return nil
	}
}
