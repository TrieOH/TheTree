package profile_schemas

import (
	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"IdentityX/ports"
	"context"
	"errors"
	"sync"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

const schemaCacheTTL = 60 * time.Second

type cachedSchema struct {
	schema      *models.ProjectProfileSchema
	notFoundErr error
	expiresAt   time.Time
}

type Repo struct {
	q     *sqlc.Queries
	dbe   database.ErrorHandler
	mu    sync.RWMutex
	cache map[uuid.UUID]cachedSchema
}

var _ ports.ProfileSchemaRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{
		q:     q,
		dbe:   database.NewErrorHandler(errs.ErrProfileSchemaNotFound),
		cache: make(map[uuid.UUID]cachedSchema),
	}
}

func schemaCacheKey(projectID *uuid.UUID) uuid.UUID {
	if projectID == nil {
		return uuid.Nil()
	}
	return *projectID
}

// db is the queries handle, on the context's transaction when it carries one.
func (r *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, r.q) }

func mapProfileSchema(src sqlc.ProjectProfileSchema) models.ProjectProfileSchema {
	return models.ProjectProfileSchema{
		ProjectID: src.ProjectID,
		Schema:    src.Schema,
		Version:   src.Version,
		Active:    src.Active,
		CreatedAt: src.CreatedAt,
		UpdatedAt: src.UpdatedAt,
	}
}

// mapUpsertedProfileSchema maps the versioned upsert's result row. The two
// sqlc types share an identical shape, so a plain conversion suffices.
func mapUpsertedProfileSchema(src sqlc.UpsertProfileSchemaRow) models.ProjectProfileSchema {
	return mapProfileSchema(sqlc.ProjectProfileSchema(src))
}

func (r *Repo) Get(ctx context.Context, projectID *uuid.UUID) (*models.ProjectProfileSchema, error) {
	key := schemaCacheKey(projectID)
	now := time.Now()

	r.mu.RLock()
	entry, ok := r.cache[key]
	r.mu.RUnlock()
	if ok && now.Before(entry.expiresAt) {
		if entry.notFoundErr != nil {
			return nil, entry.notFoundErr
		}
		cp := *entry.schema
		return &cp, nil
	}

	result, err := r.db(ctx).GetProfileSchema(ctx, projectID)
	mapped, err := database.One(result, err, r.dbe, mapProfileSchema)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			r.mu.Lock()
			r.cache[key] = cachedSchema{notFoundErr: err, expiresAt: now.Add(schemaCacheTTL)}
			r.mu.Unlock()
		}
		return nil, err
	}

	cp := *mapped
	r.mu.Lock()
	r.cache[key] = cachedSchema{schema: &cp, expiresAt: now.Add(schemaCacheTTL)}
	r.mu.Unlock()
	return mapped, nil
}

func (r *Repo) Upsert(ctx context.Context, schema models.ProjectProfileSchema) (*models.ProjectProfileSchema, error) {
	result, err := r.db(ctx).UpsertProfileSchema(ctx, sqlc.UpsertProfileSchemaParams{
		ProjectID: schema.ProjectID,
		Schema:    schema.Schema,
		Active:    schema.Active,
	})
	mapped, err := database.One(result, err, r.dbe, mapUpsertedProfileSchema)
	if err != nil {
		return nil, err
	}
	key := schemaCacheKey(schema.ProjectID)
	cp := *mapped
	r.mu.Lock()
	r.cache[key] = cachedSchema{schema: &cp, expiresAt: time.Now().Add(schemaCacheTTL)}
	r.mu.Unlock()
	return mapped, nil
}
