package secrets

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

var _ ports.SecretRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{q: q, dbe: database.NewErrorHandler(errs.ErrSecretNotFound)}
}

func (r *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, r.q) }

func (r *Repo) List(ctx context.Context, environmentID uuid.UUID) ([]models.StoredSecret, error) {
	rows, err := r.db(ctx).ListSecrets(ctx, environmentID)
	return database.Many(rows, err, r.dbe, func(s sqlc.Secret) models.StoredSecret {
		return models.StoredSecret{
			Name:      s.Name,
			Sealed:    seal.Sealed{RootKeyID: s.RootKeyID, Ciphertext: s.Ciphertext},
			UpdatedAt: s.UpdatedAt,
		}
	})
}

// Set stores secrets that were all sealed by the same vault.
func (r *Repo) Set(ctx context.Context, environmentID uuid.UUID, secrets map[string]seal.Sealed) error {
	if len(secrets) == 0 {
		return nil
	}
	params := sqlc.SetSecretsParams{EnvironmentID: environmentID}
	for name, sealed := range secrets {
		params.Names = append(params.Names, name)
		params.Ciphertexts = append(params.Ciphertexts, sealed.Ciphertext)
		params.RootKeyID = sealed.RootKeyID
	}
	return r.dbe(r.db(ctx).SetSecrets(ctx, params))
}

func (r *Repo) Delete(ctx context.Context, environmentID uuid.UUID, names []string) error {
	if len(names) == 0 {
		return nil
	}
	n, err := r.db(ctx).DeleteSecrets(ctx, sqlc.DeleteSecretsParams{EnvironmentID: environmentID, Names: names})
	if err == nil && n != int64(len(names)) {
		return errs.ErrSecretNotFound
	}
	return r.dbe(err)
}

func (r *Repo) OtherRootKeyIDs(ctx context.Context, rootKeyID string) ([]string, error) {
	ids, err := r.db(ctx).ListOtherRootKeyIDs(ctx, rootKeyID)
	return ids, r.dbe(err)
}
