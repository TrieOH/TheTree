// Package secrets manages encrypted secrets and the edge-write fence protocol.
package secrets

import (
	"context"
	"errors"
	"wspr/errs"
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
	Secrets   ports.SecretRepo
	Q         *sqlc.Queries
	Tx        database.TxRunner
	Edge      edge.Client
	RootKey   []byte
	FaultHook func(step string) error // optional test hook for crash/fault injection
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) fault(step string) error {
	if o.FaultHook != nil {
		return o.FaultHook(step)
	}
	return nil
}

func (o *Operations) ListSecrets(ctx context.Context, projectSlug string, envSlug string) ([]models.Secret, error) {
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
	if _, _, err := authz.RequireEnvRole(ctx, o.Q, env.ID, "read"); err != nil {
		return nil, err
	}
	rows, err := o.Q.ListSecrets(ctx, env.ID)
	if err != nil {
		return nil, err
	}
	out := make([]models.Secret, 0, len(rows))
	for _, r := range rows {
		plain, err := wsprcrypto.OpenAESGCM(o.RootKey, r.Nonce, r.Ciphertext, wsprcrypto.SecretAAD(env.ID, r.Name))
		if err != nil {
			return nil, err
		}
		out = append(out, models.Secret{
			ID:        r.ID,
			Name:      r.Name,
			Value:     string(plain),
			UpdatedAt: r.UpdatedAt,
		})
	}
	return out, nil
}

func (o *Operations) SetSecret(ctx context.Context, projectSlug string, envSlug string, name string, body models.SetSecretInput) (*models.Secret, error) {
	var saved models.Secret
	_, err := o.fencedWrite(ctx, projectSlug, envSlug, func(txCtx context.Context, q *sqlc.Queries, env sqlc.Environment) error {
		nonce, ct, err := wsprcrypto.SealAESGCM(o.RootKey, []byte(body.Value), wsprcrypto.SecretAAD(env.ID, name))
		if err != nil {
			return err
		}
		row, err := q.UpsertSecret(txCtx, sqlc.UpsertSecretParams{
			EnvironmentID: env.ID,
			Name:          name,
			Ciphertext:    ct,
			Nonce:         nonce,
		})
		if err != nil {
			return err
		}
		saved = models.Secret{
			ID:        row.ID,
			Name:      row.Name,
			Value:     body.Value,
			UpdatedAt: row.UpdatedAt,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

func (o *Operations) ImportSecrets(ctx context.Context, projectSlug string, envSlug string, body models.ImportSecretsInput) (*models.ImportSecretsResponse, error) {
	nextVer, err := o.fencedWrite(ctx, projectSlug, envSlug, func(txCtx context.Context, q *sqlc.Queries, env sqlc.Environment) error {
		for name, val := range body.Secrets {
			nonce, ct, err := wsprcrypto.SealAESGCM(o.RootKey, []byte(val), wsprcrypto.SecretAAD(env.ID, name))
			if err != nil {
				return err
			}
			if _, err := q.UpsertSecret(txCtx, sqlc.UpsertSecretParams{
				EnvironmentID: env.ID,
				Name:          name,
				Ciphertext:    ct,
				Nonce:         nonce,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &models.ImportSecretsResponse{
		Count:   len(body.Secrets),
		Version: nextVer,
	}, nil
}

func (o *Operations) DeleteSecret(ctx context.Context, projectSlug string, envSlug string, name string) error {
	_, err := o.fencedWrite(ctx, projectSlug, envSlug, func(txCtx context.Context, q *sqlc.Queries, env sqlc.Environment) error {
		n, err := q.DeleteSecret(txCtx, sqlc.DeleteSecretParams{
			EnvironmentID: env.ID,
			Name:          name,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return errs.ErrSecretNotFound
		}
		return nil
	})
	return err
}

// fencedWrite implements the 4-step edge write protocol:
//  1. Lock the environment in Postgres and pick version N+1.
//  2. Mark every affected D1 row "fenced at N+1". If D1 can't be reached, fail.
//  3. Commit to Postgres.
//  4. Push the new bundles at N+1.
func (o *Operations) fencedWrite(
	ctx context.Context,
	projectSlug, envSlug string,
	mutate func(txCtx context.Context, q *sqlc.Queries, env sqlc.Environment) error,
) (int64, error) {
	envLookup, err := o.Q.GetEnvironmentBySlugs(ctx, sqlc.GetEnvironmentBySlugsParams{
		ProjectSlug: projectSlug,
		EnvSlug:     envSlug,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, errs.ErrEnvironmentNotFound
		}
		return 0, err
	}
	if _, _, err := authz.RequireEnvRole(ctx, o.Q, envLookup.ID, "write"); err != nil {
		return 0, err
	}

	var nextVersion int64
	var pushItems []edge.PushItem

	err = o.Tx.WithinTx(ctx, func(txCtx context.Context) error {
		q := database.Queries(txCtx, o.Q)

		// Step 1: Lock environment and pick version N+1.
		env, err := q.LockEnvironmentForUpdate(txCtx, envLookup.ID)
		if err != nil {
			return err
		}
		nextVersion = env.Version + 1
		if err := o.fault("after_lock"); err != nil {
			return err
		}

		// Step 2: Fence every active key in D1 at N+1.
		activeKeys, err := q.ListActiveKeysByEnvironment(txCtx, env.ID)
		if err != nil {
			return err
		}
		if o.Edge != nil && o.Edge.Enabled() && len(activeKeys) > 0 {
			fenceItems := make([]edge.FenceItem, 0, len(activeKeys))
			for _, k := range activeKeys {
				fenceItems = append(fenceItems, edge.FenceItem{
					LookupHash:    k.LookupHash,
					FencedVersion: nextVersion,
					Revoked:       false,
				})
			}
			if err := o.Edge.Fence(txCtx, fenceItems); err != nil {
				return err
			}
		}
		if err := o.fault("after_fence"); err != nil {
			return err
		}

		// Step 3 (inside tx): mutate secrets, bump version, prepare bundles before commit.
		if err := mutate(txCtx, q, env); err != nil {
			return err
		}
		if _, err := q.BumpEnvironmentVersion(txCtx, sqlc.BumpEnvironmentVersionParams{
			ID:      env.ID,
			Version: nextVersion,
		}); err != nil {
			return err
		}

		if o.Edge != nil && o.Edge.Enabled() && len(activeKeys) > 0 {
			rows, err := q.ListSecrets(txCtx, env.ID)
			if err != nil {
				return err
			}
			secretMap := make(map[string]string, len(rows))
			for _, r := range rows {
				plain, err := wsprcrypto.OpenAESGCM(o.RootKey, r.Nonce, r.Ciphertext, wsprcrypto.SecretAAD(env.ID, r.Name))
				if err != nil {
					return err
				}
				secretMap[r.Name] = string(plain)
			}
			pushItems = make([]edge.PushItem, 0, len(activeKeys))
			for _, k := range activeKeys {
				bk, err := wsprcrypto.OpenAESGCM(o.RootKey, k.BundleKeyNonce, k.EncryptedBundleKey, wsprcrypto.BundleKeyAAD(k.ID))
				if err != nil {
					return err
				}
				nonceB64, ctB64, err := wsprcrypto.SealBundle(bk, k.ID, nextVersion, secretMap)
				if err != nil {
					return err
				}
				pushItems = append(pushItems, edge.PushItem{
					LookupHash: k.LookupHash,
					KeyID:      k.ID,
					Version:    nextVersion,
					Nonce:      nonceB64,
					Ciphertext: ctB64,
				})
			}
		}
		return o.fault("before_commit")
	})
	if err != nil {
		return 0, err
	}

	if err := o.fault("after_commit"); err != nil {
		// Process died after commit, before step 4 push!
		return nextVersion, nil
	}

	// Step 4: Push new bundles at N+1 (best-effort; fenced rows miss to Go if push fails).
	if o.Edge != nil && o.Edge.Enabled() && len(pushItems) > 0 {
		_ = o.Edge.Push(ctx, pushItems)
	}
	return nextVersion, nil
}
