// Package testsetup is for tests only: a real database and the rows tests
// start from. Nothing outside tests imports it.
package testsetup

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/problems"
	"Informd/internal/rules/authz"

	"lib/testing/pgtest"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/database"
	"github.com/jackc/pgx/v5/pgxpool"
)

// World is one test's database and what the operations need on top of it.
type World struct {
	Pool  *pgxpool.Pool
	DB    *db.DB
	Authz *authz.Service
}

// New is a world on a migrated Postgres, only for the test. It skips the test in
// -short mode.
func New(tb testing.TB) *World {
	tb.Helper()
	database.UseConstraints(problems.Constraints())
	pool := Postgres(tb).Pool
	queries := db.NewDB(pool)
	return &World{Pool: pool, DB: queries, Authz: authz.New(queries)}
}

// Postgres is a migrated database, only for the test.
func Postgres(tb testing.TB) *pgtest.Database {
	tb.Helper()
	_, file, _, _ := runtime.Caller(0) //nolint:dogsled // only the file matters
	return pgtest.Start(tb).Migrated(tb, filepath.Join(filepath.Dir(file), "../../db/migrations"))
}

// Person is a signed-in user.
func Person(id uuid.UUID) *idx.Identity { return &idx.Identity{Sub: idx.Subject{ID: id}} }

// As is a context signed in as a user.
func As(id uuid.UUID) context.Context { return idx.WithIdentity(context.Background(), Person(id)) }

// Caller is who ctx is signed in as: what the generated handlers pass.
func Caller(ctx context.Context) *idx.Identity {
	ident, _ := idx.RequireIdentity(ctx)
	return ident
}
