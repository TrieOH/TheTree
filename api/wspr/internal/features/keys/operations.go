package keys

import (
	"context"
	"uuid"

	"wspr/gen/db"
	"wspr/gen/errs"
	"wspr/internal/features/secrets"
	"wspr/internal/rules/authz"
	"wspr/models"

	"trieoh.com/wspr/servicekey"
)

type Deps struct {
	DB     *db.DB
	Authz  *authz.Authz
	Writer secrets.Writer
	Vault  *secrets.Vault
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListServiceKeys(ctx context.Context, caller authz.Caller, owner, project, environment string) ([]models.ServiceKey, error) {
	env, err := o.managed(ctx, caller, owner, project, environment)
	if err != nil {
		return nil, err
	}
	return o.DB.ListServiceKeys(ctx, env.ID)
}

func (o *Operations) CreateServiceKey(ctx context.Context, caller authz.Caller, owner, project, environment string, body models.CreateServiceKeyInput) (*models.CreatedServiceKey, error) {
	env, err := o.managed(ctx, caller, owner, project, environment)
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
		bundleKey := o.Vault.SealBundleKey(id, derived.BundleKey)
		key, err := o.DB.CreateServiceKey(ctx, db.CreateServiceKeyParams{
			ID:            id,
			EnvironmentID: env.ID,
			Name:          body.Name,
			LookupHash:    secrets.HashLookup(derived.Lookup),
			RootKeyID:     bundleKey.RootKeyID,
			BundleKey:     bundleKey.Ciphertext,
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

func (o *Operations) RevokeServiceKey(ctx context.Context, caller authz.Caller, owner, project, environment string, keyID uuid.UUID) error {
	env, err := o.managed(ctx, caller, owner, project, environment)
	if err != nil {
		return err
	}
	return o.Writer.Locked(ctx, env.ID, func(ctx context.Context, _ int64) error {
		return o.DB.RevokeServiceKey(ctx, db.RevokeServiceKeyParams{ID: keyID, EnvironmentID: env.ID})
	})
}

// DeleteRevokedKey needs no lock: a revoked key opens nothing, so no bundle
// changes.
func (o *Operations) DeleteRevokedKey(ctx context.Context, caller authz.Caller, owner, project, environment string, keyID uuid.UUID) error {
	env, err := o.managed(ctx, caller, owner, project, environment)
	if err != nil {
		return err
	}
	return o.DB.DeleteRevokedServiceKey(ctx, db.DeleteRevokedServiceKeyParams{ID: keyID, EnvironmentID: env.ID})
}

func (o *Operations) managed(ctx context.Context, caller authz.Caller, owner, project, environment string) (*models.Environment, error) {
	return o.Authz.Environment(ctx, caller, models.EnvironmentRef{Owner: owner, Project: project, Environment: environment}, models.RoleManage)
}

// GetBundle is the secrets of the environment the calling key belongs to,
// encrypted so only that key opens them.
func (o *Operations) GetBundle(ctx context.Context) (*models.Bundle, error) {
	keyID, ok := ctx.Value(keyIDKey{}).(uuid.UUID)
	if !ok {
		return nil, errs.ErrInvalidServiceKey
	}
	rows, err := o.DB.GetKeyWithSecrets(ctx, keyID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errs.ErrInvalidServiceKey // revoked since the request was let in
	}
	key, version := rows[0].ServiceKey, rows[0].Version
	bundleKey, err := o.Vault.OpenBundleKey(key.ID, secrets.Sealed{RootKeyID: key.RootKeyID, Ciphertext: key.BundleKey})
	if err != nil {
		return nil, err
	}
	values := make(map[string]string, len(rows))
	for _, r := range rows {
		if r.SecretName == nil {
			continue
		}
		values[*r.SecretName], err = o.Vault.OpenSecret(key.EnvironmentID, *r.SecretName, secrets.Sealed{RootKeyID: *r.SecretRootKeyID, Ciphertext: r.SecretCiphertext})
		if err != nil {
			return nil, err
		}
	}
	ciphertext, err := servicekey.Seal(bundleKey, key.ID, version, values)
	if err != nil {
		return nil, err
	}
	return &models.Bundle{KeyID: key.ID, Version: version, Ciphertext: ciphertext}, nil
}

type keyIDKey struct{}

// Authenticate sets only the key ID, never an owner: a service key opens its bundle and nothing else.
func (o *Operations) Authenticate(ctx context.Context, lookup string) (context.Context, error) {
	id, err := o.DB.GetActiveKeyID(ctx, secrets.HashLookup(lookup))
	if err != nil {
		return nil, err
	}
	return context.WithValue(ctx, keyIDKey{}, id), nil
}
