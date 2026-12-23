package keys

import (
	"context"
	"uuid"

	"wspr/errs"
	"wspr/internal/seal"
	"wspr/internal/sqlc"
	"wspr/models"
	"wspr/ports"

	"github.com/TrieOH/ts/kit/database"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.KeyRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{q: q, dbe: database.NewErrorHandler(errs.ErrServiceKeyNotFound)}
}

func (r *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, r.q) }

func mapKey(k sqlc.ServiceKey) models.ServiceKey {
	return models.ServiceKey{ID: k.ID, Name: k.Name, CreatedAt: k.CreatedAt, RevokedAt: k.RevokedAt}
}

func (r *Repo) Create(ctx context.Context, key models.NewServiceKey) (*models.ServiceKey, error) {
	row, err := r.db(ctx).CreateServiceKey(ctx, sqlc.CreateServiceKeyParams{
		ID:            key.ID,
		EnvironmentID: key.EnvironmentID,
		Name:          key.Name,
		LookupHash:    key.LookupHash,
		RootKeyID:     key.BundleKey.RootKeyID,
		BundleKey:     key.BundleKey.Ciphertext,
	})
	return database.One(row, err, r.dbe, mapKey)
}

func (r *Repo) List(ctx context.Context, environmentID uuid.UUID) ([]models.ServiceKey, error) {
	rows, err := r.db(ctx).ListServiceKeys(ctx, environmentID)
	return database.Many(rows, err, r.dbe, mapKey)
}

func (r *Repo) Revoke(ctx context.Context, environmentID, keyID uuid.UUID) error {
	n, err := r.db(ctx).RevokeServiceKey(ctx, sqlc.RevokeServiceKeyParams{ID: keyID, EnvironmentID: environmentID})
	if err == nil && n == 0 {
		return errs.ErrServiceKeyNotFound
	}
	return r.dbe(err)
}

func (r *Repo) DeleteRevoked(ctx context.Context, environmentID, keyID uuid.UUID) error {
	n, err := r.db(ctx).DeleteRevokedServiceKey(ctx, sqlc.DeleteRevokedServiceKeyParams{ID: keyID, EnvironmentID: environmentID})
	if err == nil && n == 0 {
		return errs.ErrServiceKeyNotFound
	}
	return r.dbe(err)
}

func (r *Repo) FindActive(ctx context.Context, lookupHash []byte) (uuid.UUID, error) {
	id, err := r.db(ctx).GetActiveKeyID(ctx, lookupHash)
	return id, r.dbe(err, errs.ErrInvalidServiceKey)
}

func (r *Repo) WithSecrets(ctx context.Context, keyID uuid.UUID) (*models.KeyWithSecrets, error) {
	rows, err := r.db(ctx).GetKeyWithSecrets(ctx, keyID)
	if err != nil {
		return nil, r.dbe(err)
	}
	if len(rows) == 0 {
		return nil, errs.ErrInvalidServiceKey // revoked since the request was let in
	}
	key := &models.KeyWithSecrets{
		KeyID:         rows[0].ServiceKey.ID,
		EnvironmentID: rows[0].ServiceKey.EnvironmentID,
		BundleKey:     seal.Sealed{RootKeyID: rows[0].ServiceKey.RootKeyID, Ciphertext: rows[0].ServiceKey.BundleKey},
		Version:       rows[0].Version,
	}
	for _, row := range rows {
		if row.SecretName == nil {
			continue // no secrets yet
		}
		key.Secrets = append(key.Secrets, models.StoredSecret{
			Name:   *row.SecretName,
			Sealed: seal.Sealed{RootKeyID: *row.SecretRootKeyID, Ciphertext: row.SecretCiphertext},
		})
	}
	return key, nil
}
