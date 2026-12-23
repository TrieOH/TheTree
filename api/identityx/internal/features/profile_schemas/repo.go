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
	"github.com/jackc/pgx/v5"
)

const schemaCacheTTL = 60 * time.Second

type cachedSchema struct {
	schema      *models.ProjectProfileSchema
	notFoundErr error
	expiresAt   time.Time
}

type schemaKey struct {
	scope     models.ProfileSchemaScope
	projectID uuid.UUID
}

type Repo struct {
	q     *sqlc.Queries
	dbe   database.ErrorHandler
	mu    sync.RWMutex
	cache map[schemaKey]cachedSchema
}

var _ ports.ProfileSchemaRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{
		q:     q,
		dbe:   database.NewErrorHandler(errs.ErrProfileSchemaNotFound),
		cache: make(map[schemaKey]cachedSchema),
	}
}

func normalizeScope(scope models.ProfileSchemaScope) models.ProfileSchemaScope {
	if scope == "" {
		return models.ProfileSchemaScopeActor
	}
	return scope
}

func schemaCacheKey(scope models.ProfileSchemaScope, projectID *uuid.UUID) schemaKey {
	id := uuid.Nil()
	if projectID != nil {
		id = *projectID
	}
	return schemaKey{scope: normalizeScope(scope), projectID: id}
}

// db is the queries handle, on the context's transaction when it carries one.
func (r *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, r.q) }

func mapProfileSchema(src sqlc.ProjectProfileSchema) models.ProjectProfileSchema {
	return models.ProjectProfileSchema{
		Scope:     models.ProfileSchemaScope(src.Scope),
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

func (r *Repo) Get(ctx context.Context, scope models.ProfileSchemaScope, projectID *uuid.UUID) (*models.ProjectProfileSchema, error) {
	scope = normalizeScope(scope)
	key := schemaCacheKey(scope, projectID)
	now := time.Now()

	r.mu.RLock()
	entry, ok := r.cache[key]
	r.mu.RUnlock()
	if ok && now.Before(entry.expiresAt) {
		if entry.notFoundErr != nil {
			return nil, entry.notFoundErr
		}
		cp := new(*entry.schema)
		return cp, nil
	}

	result, err := r.db(ctx).GetProfileSchema(ctx, sqlc.GetProfileSchemaParams{
		Scope:     string(scope),
		ProjectID: projectID,
	})
	mapped, err := database.One(result, err, r.dbe, mapProfileSchema)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			r.mu.Lock()
			r.cache[key] = cachedSchema{notFoundErr: err, expiresAt: now.Add(schemaCacheTTL)}
			r.mu.Unlock()
		}
		return nil, err
	}

	cp := new(*mapped)
	r.mu.Lock()
	r.cache[key] = cachedSchema{schema: cp, expiresAt: now.Add(schemaCacheTTL)}
	r.mu.Unlock()
	return mapped, nil
}

func (r *Repo) Upsert(ctx context.Context, schema models.ProjectProfileSchema) (*models.ProjectProfileSchema, error) {
	scope := normalizeScope(schema.Scope)
	result, err := r.db(ctx).UpsertProfileSchema(ctx, sqlc.UpsertProfileSchemaParams{
		Scope:     string(scope),
		ProjectID: schema.ProjectID,
		Schema:    schema.Schema,
		Active:    schema.Active,
	})
	mapped, err := database.One(result, err, r.dbe, mapUpsertedProfileSchema)
	if err != nil {
		return nil, err
	}
	r.remember(*mapped)
	return mapped, nil
}

// QueueUpsert is Upsert in a batch.
func (r *Repo) QueueUpsert(b *pgx.Batch, schema models.ProjectProfileSchema, out *models.ProjectProfileSchema) {
	scope := normalizeScope(schema.Scope)
	args := []any{string(scope), schema.ProjectID, schema.Schema, schema.Active}
	b.Queue(sqlc.UpsertProfileSchema, args...).Query(func(rows pgx.Rows) error {
		row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[sqlc.UpsertProfileSchemaRow])
		if err != nil {
			return r.dbe(err)
		}
		*out = mapUpsertedProfileSchema(row)
		r.remember(*out)
		return nil
	})
}

// remember caches a schema just written.
func (r *Repo) remember(schema models.ProjectProfileSchema) {
	r.mu.Lock()
	r.cache[schemaCacheKey(schema.Scope, schema.ProjectID)] = cachedSchema{schema: &schema, expiresAt: time.Now().Add(schemaCacheTTL)}
	r.mu.Unlock()
}
