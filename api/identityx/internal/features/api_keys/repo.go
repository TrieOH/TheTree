package api_keys

import (
	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"IdentityX/ports"
	"context"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.APIKeysRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{
		q:   q,
		dbe: database.NewErrorHandler(errs.ErrAPIKeyNotFound),
	}
}

// db is the queries handle, on the context's transaction when it carries one.
func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func derefUUID(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil()
	}
	return *id
}

func mapAPIKey(src sqlc.ApiKey) models.APIKey {
	return models.APIKey{
		ID:            src.ID,
		SubjectID:     src.SubjectID,
		ProjectID:     src.ProjectID,
		Name:          src.Name,
		DisplayPrefix: src.DisplayPrefix,
		KeyHash:       src.KeyHash,
		Metadata:      src.Metadata,
		ExpiresAt:     src.ExpiresAt,
		RevokedAt:     src.RevokedAt,
		LastUsedAt:    src.LastUsedAt,
		CreatedBy:     derefUUID(src.CreatedBy),
		CreatedAt:     src.CreatedAt,
	}
}

func (repo *Repo) Create(ctx context.Context, toCreate models.APIKey) (*models.APIKey, error) {
	createdBy := toCreate.CreatedBy
	row, err := repo.db(ctx).CreateApiKey(ctx, sqlc.CreateApiKeyParams{
		SubjectID:     toCreate.SubjectID,
		ProjectID:     toCreate.ProjectID,
		Name:          toCreate.Name,
		DisplayPrefix: toCreate.DisplayPrefix,
		KeyHash:       toCreate.KeyHash,
		CreatedBy:     &createdBy,
		ExpiresAt:     toCreate.ExpiresAt,
	})
	return database.One(row, err, repo.dbe, mapAPIKey)
}

func (repo *Repo) GetByPrefix(ctx context.Context, prefix string) (*models.APIKey, error) {
	row, err := repo.db(ctx).GetApiKeyByPrefix(ctx, prefix)
	return database.One(row, err, repo.dbe, mapAPIKey)
}

func (repo *Repo) GetWithActorByPrefix(ctx context.Context, prefix string) (*models.APIKey, *models.Actor, error) {
	row, err := repo.db(ctx).GetApiKeyWithActorByPrefix(ctx, prefix)
	if err != nil {
		return nil, nil, repo.dbe(err)
	}
	key := &models.APIKey{
		ID:            row.ID,
		SubjectID:     row.SubjectID,
		ProjectID:     row.ProjectID,
		Name:          row.Name,
		DisplayPrefix: row.DisplayPrefix,
		KeyHash:       row.KeyHash,
		Metadata:      row.Metadata,
		ExpiresAt:     row.ExpiresAt,
		RevokedAt:     row.RevokedAt,
		LastUsedAt:    row.LastUsedAt,
		CreatedBy:     derefUUID(row.CreatedBy),
		CreatedAt:     row.CreatedAt,
	}
	actor := &models.Actor{
		ID:         row.ActorID,
		ProjectID:  row.ActorProjectID,
		AuthMethod: models.AuthMethod(row.ActorAuthMethod),
		VerifiedAt: row.ActorVerifiedAt,
		Email:      row.ActorEmail,
		Type:       models.ActorType(row.ActorType),
		Metadata:   row.ActorMetadata,
		CreatedAt:  row.ActorCreatedAt,
		UpdatedAt:  row.ActorUpdatedAt,
	}
	return key, actor, nil
}

func (repo *Repo) ListByProject(ctx context.Context, projectID uuid.UUID) ([]models.APIKey, error) {
	rows, err := repo.db(ctx).ListProjectApiKeys(ctx, &projectID)
	return database.Many(rows, err, repo.dbe, mapAPIKey)
}

func (repo *Repo) RevokeByProject(ctx context.Context, projectID, keyID uuid.UUID) (*models.APIKey, error) {
	row, err := repo.db(ctx).RevokeProjectApiKey(ctx, sqlc.RevokeProjectApiKeyParams{
		ID:        keyID,
		ProjectID: &projectID,
	})
	return database.One(row, err, repo.dbe, mapAPIKey)
}

func (repo *Repo) ListPlatform(ctx context.Context) ([]models.APIKey, error) {
	rows, err := repo.db(ctx).ListPlatformApiKeys(ctx)
	return database.Many(rows, err, repo.dbe, mapAPIKey)
}

func (repo *Repo) RevokePlatform(ctx context.Context, keyID uuid.UUID) (*models.APIKey, error) {
	row, err := repo.db(ctx).RevokePlatformApiKey(ctx, keyID)
	return database.One(row, err, repo.dbe, mapAPIKey)
}
