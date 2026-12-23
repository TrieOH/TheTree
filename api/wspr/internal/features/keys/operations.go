// Package keys is the service keys feature: creating and revoking them, and
// the bundle each one opens.
package keys

import (
	"context"
	"uuid"

	"wspr/errs"
	"wspr/internal/authz"
	"wspr/internal/envwrite"
	"wspr/internal/seal"
	"wspr/models"
	"wspr/ports"

	"trieoh.com/wspr/servicekey"
)

type Deps struct {
	Keys   ports.KeyRepo
	Authz  *authz.Authz
	Writer envwrite.Writer
	Vault  *seal.Vault
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListServiceKeys(ctx context.Context, owner, project, environment string) ([]models.ServiceKey, error) {
	env, err := o.managed(ctx, owner, project, environment)
	if err != nil {
		return nil, err
	}
	return o.Keys.List(ctx, env.ID)
}

func (o *Operations) CreateServiceKey(ctx context.Context, owner, project, environment string, body models.CreateServiceKeyInput) (*models.CreatedServiceKey, error) {
	env, err := o.managed(ctx, owner, project, environment)
	if err != nil {
		return nil, err
	}
	raw, id := servicekey.New(), uuid.New()
	derived, err := servicekey.Derive(raw)
	if err != nil {
		return nil, err
	}
	created := &models.CreatedServiceKey{Key: raw}
	err = o.Writer.Locked(ctx, env.ID, func(ctx context.Context, _ int64) error {
		key, err := o.Keys.Create(ctx, models.NewServiceKey{
			ID:            id,
			EnvironmentID: env.ID,
			Name:          body.Name,
			LookupHash:    seal.HashLookup(derived.Lookup),
			BundleKey:     o.Vault.SealBundleKey(id, derived.BundleKey),
		})
		if err != nil {
			return err
		}
		created.ServiceKey = *key
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (o *Operations) RevokeServiceKey(ctx context.Context, owner, project, environment string, keyID uuid.UUID) error {
	env, err := o.managed(ctx, owner, project, environment)
	if err != nil {
		return err
	}
	return o.Writer.Locked(ctx, env.ID, func(ctx context.Context, _ int64) error {
		return o.Keys.Revoke(ctx, env.ID, keyID)
	})
}

// DeleteRevokedKey needs no lock: a revoked key opens nothing, so no bundle
// changes.
func (o *Operations) DeleteRevokedKey(ctx context.Context, owner, project, environment string, keyID uuid.UUID) error {
	env, err := o.managed(ctx, owner, project, environment)
	if err != nil {
		return err
	}
	return o.Keys.DeleteRevoked(ctx, env.ID, keyID)
}

func (o *Operations) managed(ctx context.Context, owner, project, environment string) (*models.Environment, error) {
	return o.Authz.Environment(ctx, models.EnvironmentRef{Owner: owner, Project: project, Environment: environment}, models.RoleManage)
}

// GetBundle is the secrets of the environment the calling key belongs to,
// encrypted so only that key opens them.
func (o *Operations) GetBundle(ctx context.Context) (*models.Bundle, error) {
	keyID, ok := ctx.Value(keyIDKey{}).(uuid.UUID)
	if !ok {
		return nil, errs.ErrInvalidServiceKey
	}
	key, err := o.Keys.WithSecrets(ctx, keyID)
	if err != nil {
		return nil, err
	}
	bundleKey, err := o.Vault.OpenBundleKey(key.KeyID, key.BundleKey)
	if err != nil {
		return nil, err
	}
	secrets := make(map[string]string, len(key.Secrets))
	for _, s := range key.Secrets {
		secrets[s.Name], err = o.Vault.OpenSecret(key.EnvironmentID, s.Name, s.Sealed)
		if err != nil {
			return nil, err
		}
	}
	ciphertext, err := servicekey.Seal(bundleKey, key.KeyID, key.Version, secrets)
	if err != nil {
		return nil, err
	}
	return &models.Bundle{KeyID: key.KeyID, Version: key.Version, Ciphertext: ciphertext}, nil
}

type keyIDKey struct{}

// Authenticate puts the service key a lookup value belongs to on the
// context. It gives no owner: a service key opens its bundle, nothing else.
func (o *Operations) Authenticate(ctx context.Context, lookup string) (context.Context, error) {
	id, err := o.Keys.FindActive(ctx, seal.HashLookup(lookup))
	if err != nil {
		return nil, err
	}
	return context.WithValue(ctx, keyIDKey{}, id), nil
}
