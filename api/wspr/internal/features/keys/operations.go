// Package keys manages per-environment service keys and encrypted bundle reads.
package keys

import (
	"context"
	"errors"
	"uuid"
	"wspr/errs"
	"wspr/internal/authctx"
	"wspr/internal/authz"
	"wspr/internal/edge"
	"wspr/internal/sqlc"
	"wspr/internal/wsprcrypto"
	"wspr/models"
	"wspr/ports"

	"github.com/TrieOH/ts/kit/database"
	"github.com/jackc/pgx/v5"
)

type Deps struct {
	Keys      ports.KeyRepo
	Q         *sqlc.Queries
	Tx        database.TxRunner
	Edge      edge.Client
	RootKey   []byte
	FaultHook func(step string) error
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) fault(step string) error {
	if o.FaultHook != nil {
		return o.FaultHook(step)
	}
	return nil
}

func (o *Operations) ListKeys(ctx context.Context, projectSlug string, envSlug string) ([]models.Key, error) {
	env, err := o.Q.GetEnvironmentBySlugs(ctx, sqlc.GetEnvironmentBySlugsParams{
		ProjectSlug: projectSlug,
		EnvSlug:     envSlug,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errs.ErrEnvironmentNotFound
		}
		return nil, err
	}
	if _, _, err := authz.RequireEnvRole(ctx, o.Q, env.ID, "manage"); err != nil {
		return nil, err
	}
	rows, err := o.Q.ListKeys(ctx, env.ID)
	if err != nil {
		return nil, err
	}
	out := make([]models.Key, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapKey(r))
	}
	return out, nil
}

func (o *Operations) CreateKey(ctx context.Context, projectSlug string, envSlug string, body models.CreateKeyInput) (*models.CreatedKey, error) {
	env, err := o.Q.GetEnvironmentBySlugs(ctx, sqlc.GetEnvironmentBySlugsParams{
		ProjectSlug: projectSlug,
		EnvSlug:     envSlug,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errs.ErrEnvironmentNotFound
		}
		return nil, err
	}
	if _, _, err := authz.RequireEnvRole(ctx, o.Q, env.ID, "manage"); err != nil {
		return nil, err
	}

	rawKey, lookupHash, bundleKey, err := wsprcrypto.GenerateServiceKey(env.Slug)
	if err != nil {
		return nil, err
	}
	keyID := uuid.New()
	bkNonce, bkCiphertext, err := wsprcrypto.SealAESGCM(o.RootKey, bundleKey, wsprcrypto.BundleKeyAAD(keyID))
	if err != nil {
		return nil, err
	}

	row, err := o.Q.CreateKey(ctx, sqlc.CreateKeyParams{
		ID:                 keyID,
		EnvironmentID:      env.ID,
		Name:               body.Name,
		LookupHash:         lookupHash,
		EncryptedBundleKey: bkCiphertext,
		BundleKeyNonce:     bkNonce,
	})
	if err != nil {
		return nil, err
	}

	// Best-effort initial push to D1 so first read can hit edge immediately.
	if o.Edge != nil && o.Edge.Enabled() {
		if bundle, err := o.buildBundle(ctx, env.ID, row); err == nil {
			_ = o.Edge.Push(ctx, []edge.PushItem{{
				LookupHash: row.LookupHash,
				KeyID:      bundle.KeyID,
				Version:    bundle.Version,
				Nonce:      bundle.Nonce,
				Ciphertext: bundle.Ciphertext,
			}})
		}
	}

	return &models.CreatedKey{
		Key:    mapKey(row),
		RawKey: rawKey,
	}, nil
}

func (o *Operations) RevokeKey(ctx context.Context, projectSlug string, envSlug string, keyID uuid.UUID) (*models.Key, error) {
	envLookup, err := o.Q.GetEnvironmentBySlugs(ctx, sqlc.GetEnvironmentBySlugsParams{
		ProjectSlug: projectSlug,
		EnvSlug:     envSlug,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errs.ErrEnvironmentNotFound
		}
		return nil, err
	}
	if _, _, err := authz.RequireEnvRole(ctx, o.Q, envLookup.ID, "manage"); err != nil {
		return nil, err
	}

	var revoked sqlc.ServiceKey
	err = o.Tx.WithinTx(ctx, func(txCtx context.Context) error {
		q := database.Queries(txCtx, o.Q)
		env, err := q.LockEnvironmentForUpdate(txCtx, envLookup.ID)
		if err != nil {
			return err
		}
		k, err := q.GetKeyByID(txCtx, sqlc.GetKeyByIDParams{
			ID:            keyID,
			EnvironmentID: env.ID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.ErrKeyNotFound
			}
			return err
		}
		if err := o.fault("revoke_after_lock"); err != nil {
			return err
		}

		// Permanently fence the key's row in D1; row is never deleted.
		if o.Edge != nil && o.Edge.Enabled() {
			if err := o.Edge.Fence(txCtx, []edge.FenceItem{{
				LookupHash:    k.LookupHash,
				FencedVersion: env.Version + 1,
				Revoked:       true,
			}}); err != nil {
				return err
			}
		}
		if err := o.fault("revoke_after_fence"); err != nil {
			return err
		}

		revoked, err = q.RevokeKey(txCtx, sqlc.RevokeKeyParams{
			ID:            keyID,
			EnvironmentID: env.ID,
		})
		if err != nil {
			return err
		}
		return o.fault("revoke_before_commit")
	})
	if err != nil {
		return nil, err
	}
	out := mapKey(revoked)
	return &out, nil
}

func (o *Operations) GetBundle(ctx context.Context) (*models.EncryptedBundle, error) {
	caller, ok := authctx.From(ctx)
	if !ok || caller.Kind != authctx.KindServiceKey {
		return nil, errs.ErrInvalidServiceKey
	}
	k, err := o.Q.GetKeyByLookupHash(ctx, caller.LookupHash)
	if err != nil || k.RevokedAt != nil {
		return nil, errs.ErrInvalidServiceKey
	}
	bundle, err := o.buildBundle(ctx, k.EnvironmentID, k)
	if err != nil {
		return nil, err
	}
	// Refill D1 after a miss under the same monotonic fence/version rule.
	if o.Edge != nil && o.Edge.Enabled() {
		_ = o.Edge.Push(ctx, []edge.PushItem{{
			LookupHash: k.LookupHash,
			KeyID:      bundle.KeyID,
			Version:    bundle.Version,
			Nonce:      bundle.Nonce,
			Ciphertext: bundle.Ciphertext,
		}})
	}
	return bundle, nil
}

func (o *Operations) buildBundle(ctx context.Context, envID uuid.UUID, k sqlc.ServiceKey) (*models.EncryptedBundle, error) {
	env, err := o.Q.GetEnvironmentByID(ctx, envID)
	if err != nil {
		return nil, err
	}
	rows, err := o.Q.ListSecrets(ctx, envID)
	if err != nil {
		return nil, err
	}
	secretMap := make(map[string]string, len(rows))
	for _, r := range rows {
		plain, err := wsprcrypto.OpenAESGCM(o.RootKey, r.Nonce, r.Ciphertext, wsprcrypto.SecretAAD(envID, r.Name))
		if err != nil {
			return nil, err
		}
		secretMap[r.Name] = string(plain)
	}
	bk, err := wsprcrypto.OpenAESGCM(o.RootKey, k.BundleKeyNonce, k.EncryptedBundleKey, wsprcrypto.BundleKeyAAD(k.ID))
	if err != nil {
		return nil, err
	}
	nonceB64, ctB64, err := wsprcrypto.SealBundle(bk, k.ID, env.Version, secretMap)
	if err != nil {
		return nil, err
	}
	return &models.EncryptedBundle{
		KeyID:      k.ID,
		Version:    env.Version,
		Nonce:      nonceB64,
		Ciphertext: ctB64,
	}, nil
}

func mapKey(r sqlc.ServiceKey) models.Key {
	return models.Key{
		ID:            r.ID,
		EnvironmentID: r.EnvironmentID,
		Name:          r.Name,
		RevokedAt:     r.RevokedAt,
		CreatedAt:     r.CreatedAt,
	}
}
