// Package profileschemas reads and writes the profile schemas, keeping them
// in memory: every profile write and most profile reads need one.
package profileschemas

import (
	"context"
	"errors"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/cache"
	"github.com/TrieOH/ts/kit/database"
)

const (
	// cacheTTL bounds how long another instance's write goes unseen.
	cacheTTL  = 60 * time.Second
	cacheSize = 10_000
)

type key struct {
	scope     models.ProfileSchemaScope
	projectID uuid.UUID // the zero UUID for the platform's
}

func keyOf(scope models.ProfileSchemaScope, projectID *uuid.UUID) key {
	k := key{scope: scope}
	if projectID != nil {
		k.projectID = *projectID
	}
	return k
}

// Store is the profile schemas. Each instance of the API has one.
type Store struct {
	db *sqlc.DB
	// kept holds a nil schema for a scope that has none, so that isn't asked
	// again and again either.
	kept *cache.Cache[key, *models.ProjectProfileSchema]
}

func NewStore(db *sqlc.DB) *Store {
	return &Store{db: db, kept: cache.New[key, *models.ProjectProfileSchema](cacheSize, cacheTTL)}
}

// Get is a scope's schema, or ErrProfileSchemaNotFound. The caller may change
// what it gets.
func (s *Store) Get(ctx context.Context, scope models.ProfileSchemaScope, projectID *uuid.UUID) (*models.ProjectProfileSchema, error) {
	schema, err := s.kept.Get(ctx, keyOf(scope, projectID), func(ctx context.Context) (*models.ProjectProfileSchema, error) {
		schema, err := s.db.GetProfileSchema(ctx, sqlc.GetProfileSchemaParams{Scope: scope, ProjectID: projectID})
		if errors.Is(err, database.ErrNotFound) {
			return nil, nil //nolint:nilnil // kept as a scope with no schema
		}
		return schema, err
	})
	if err != nil {
		return nil, err
	}
	if schema == nil {
		return nil, &database.NotFoundError{Named: errs.ErrProfileSchemaNotFound}
	}
	return new(*schema), nil
}

// Upsert writes a scope's schema and keeps it at once. It doesn't know about
// transactions: one that rolls back leaves the schema kept until it expires.
func (s *Store) Upsert(ctx context.Context, in sqlc.UpsertProfileSchemaParams) (*models.ProjectProfileSchema, error) {
	schema, err := s.db.UpsertProfileSchema(ctx, in)
	if err != nil {
		return nil, err
	}
	s.Keep(*schema)
	return schema, nil
}

// Keep remembers a schema that was just written.
func (s *Store) Keep(schema models.ProjectProfileSchema) {
	s.kept.Set(keyOf(schema.Scope, schema.ProjectID), &schema)
}
