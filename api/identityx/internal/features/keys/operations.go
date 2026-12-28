package keys

import (
	"context"
	"log/slog"
	"uuid"

	"IdentityX/gen/db"
	queued "IdentityX/gen/jobs"
	"lib/crypto"

	"github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

type Deps struct {
	DB      *db.DB
	Manager *Manager
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// Jobs is what keys does on its own. Boot provisions every scope's keys too;
// this keeps them fresh while the service stays up for longer than one lives.
func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.Daily("keys.rotate", o.Rotate)}
}

// Rotate rotates and retires the keys of every scope whose time has come.
func (o *Operations) Rotate(ctx context.Context) error { return o.Manager.EnsureAll(ctx) }

// Changed tells whoever caches the published keys that they changed: on
// Cloudflare the Worker in front of the container drops its copy. In-process
// nothing caches it.
type Changed struct{}

func (Changed) Kind() string { return "jwks.changed" }

// ForCarrier says it's for whoever carries the queue (jobs.Signal).
func (Changed) ForCarrier() {}

// Announce sends Changed, for WithOnChange. If that can't be queued it's a real
// loss: the Worker can keep the old list for up to a week, and other APIs
// refuse tokens signed with the new key.
func Announce(queue *queued.Queue) func(context.Context) {
	return func(ctx context.Context) {
		err := queue.Signal(ctx, Changed{})
		if err != nil {
			telemetry.Log().ErrorContext(ctx, "could not announce a JWKS change; the Worker's cached JWKS is stale", telemetry.Err(err))
		}
	}
}

// GetJWKS publishes the public signing keys of a scope, the keys of a JWKS
// document, so clients can verify tokens without holding keys themselves. A missing
// project surfaces as not found.
func (o *Operations) GetJWKS(ctx context.Context, projectID *uuid.UUID) (*[]map[string]any, error) {
	if projectID != nil {
		_, err := o.DB.GetProjectByID(ctx, *projectID)
		if err != nil {
			return nil, err
		}
	}

	keys, err := o.DB.GetActiveSigningKeys(ctx, projectID)
	if err != nil {
		return nil, err
	}

	jwks := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		jwk, err := crypto.PublicKeyToJWKS(k.ID.String(), k.PublicKey)
		if err != nil {
			telemetry.Log().WarnContext(ctx, "skipping malformed key", slog.String("key_id", k.ID.String()), telemetry.Err(err))
			continue
		}
		jwks = append(jwks, jwk)
	}

	return &jwks, nil
}
