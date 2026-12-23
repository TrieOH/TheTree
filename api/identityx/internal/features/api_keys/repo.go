package api_keys

import (
	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"IdentityX/ports"
	"context"
	"sync"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

// apiKeyCacheTTL bounds how long verified API-key lookups stay cached in memory.
// Passive (no background goroutine/ticker), so it never keeps the container awake.
const (
	apiKeyCacheTTL     = 30 * time.Second
	apiKeyCacheMaxSize = 1024
)

type cachedAPIKey struct {
	key       models.APIKey
	actor     models.Actor
	expiresAt time.Time
}

type Repo struct {
	q     *sqlc.Queries
	dbe   database.ErrorHandler
	mu    sync.RWMutex
	cache map[string]cachedAPIKey
}

var _ ports.APIKeysRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{
		q:     q,
		dbe:   database.NewErrorHandler(errs.ErrAPIKeyNotFound),
		cache: make(map[string]cachedAPIKey),
	}
}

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
	createdBy := new(toCreate.CreatedBy)
	row, err := repo.db(ctx).CreateApiKey(ctx, sqlc.CreateApiKeyParams{
		SubjectID:     toCreate.SubjectID,
		ProjectID:     toCreate.ProjectID,
		Name:          toCreate.Name,
		DisplayPrefix: toCreate.DisplayPrefix,
		KeyHash:       toCreate.KeyHash,
		CreatedBy:     createdBy,
		ExpiresAt:     toCreate.ExpiresAt,
	})
	return database.One(row, err, repo.dbe, mapAPIKey)
}

func (repo *Repo) GetByPrefix(ctx context.Context, prefix string) (*models.APIKey, error) {
	row, err := repo.db(ctx).GetApiKeyByPrefix(ctx, prefix)
	return database.One(row, err, repo.dbe, mapAPIKey)
}

// GetWithActorByPrefix caches verified lookups for apiKeyCacheTTL (30s) in
// process memory; revocations on another instance or actor/project
// deactivations may remain accepted until the entry expires.
func (repo *Repo) GetWithActorByPrefix(ctx context.Context, prefix string) (*models.APIKey, *models.Actor, error) {
	now := time.Now()
	repo.mu.RLock()
	entry, ok := repo.cache[prefix]
	repo.mu.RUnlock()
	if ok && now.Before(entry.expiresAt) {
		k := new(entry.key)
		a := new(entry.actor)
		return k, a, nil
	}

	row, err := repo.db(ctx).GetApiKeyWithActorByPrefix(ctx, prefix)
	if err != nil {
		return nil, nil, repo.dbe(err)
	}
	key := models.APIKey{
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
	actor := models.Actor{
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

	repo.mu.Lock()
	if len(repo.cache) >= apiKeyCacheMaxSize {
		for k, v := range repo.cache {
			if !now.Before(v.expiresAt) {
				delete(repo.cache, k)
			}
		}
	}
	repo.cache[prefix] = cachedAPIKey{
		key:       key,
		actor:     actor,
		expiresAt: now.Add(apiKeyCacheTTL),
	}
	repo.mu.Unlock()

	return &key, &actor, nil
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
	mapped, err := database.One(row, err, repo.dbe, mapAPIKey)
	if err != nil {
		return nil, err
	}
	repo.mu.Lock()
	delete(repo.cache, mapped.DisplayPrefix)
	repo.mu.Unlock()
	return mapped, nil
}
