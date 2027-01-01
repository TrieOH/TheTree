package pgtest

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// Migrate runs a folder's migrations that this database doesn't have yet.
func (db *Database) Migrate(tb TB, folder string) {
	tb.Helper()
	err := migrate(context.Background(), db.Pool, os.DirFS(folder), goose.MaxVersion)
	if err != nil {
		tb.Fatalf("pgtest: %s: %v", folder, err)
	}
}

// MigrateTo goes up or down to a version, to test one migration.
func (db *Database) MigrateTo(tb TB, folder string, version int64) {
	tb.Helper()
	err := migrate(context.Background(), db.Pool, os.DirFS(folder), version)
	if err != nil {
		tb.Fatalf("pgtest: %s to %d: %v", folder, version, err)
	}
}

func migrate(ctx context.Context, pool *pgxpool.Pool, migrations fs.FS, version int64) error {
	db := stdlib.OpenDBFromPool(pool)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations)
	if err != nil {
		return err
	}
	current, err := provider.GetDBVersion(ctx)
	if err != nil {
		return err
	}
	if version < current {
		_, err = provider.DownTo(ctx, version)
		return err
	}
	_, err = provider.UpTo(ctx, version)
	return err
}

// snapshot is the database that has only a folder's migrations. It's called
// after what they say, so every run uses the same one until they change.
func (pg *Postgres) snapshot(ctx context.Context, folder string) (string, error) {
	migrations := os.DirFS(folder)
	hash := sha256.New()
	files, err := fs.Glob(migrations, "*.sql")
	if err != nil {
		return "", err
	}
	for _, file := range files {
		sql, err := fs.ReadFile(migrations, file)
		if err != nil {
			return "", err
		}
		_, _ = fmt.Fprintf(hash, "%s\n%s\n", file, sql)
	}
	name := fmt.Sprintf("snapshot_%.12x", hash.Sum(nil))

	exists, err := pg.exists(ctx, name)
	if err != nil || exists {
		return name, err
	}
	err = pg.makeSnapshot(ctx, name, migrations)
	if err != nil {
		// Another run may have made it first.
		exists, _ = pg.exists(ctx, name)
		if !exists {
			return "", err
		}
	}
	return name, nil
}

func (pg *Postgres) exists(ctx context.Context, database string) (exists bool, err error) {
	err = pg.admin.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pg_database WHERE datname = $1)`, database).Scan(&exists)
	return exists, err
}

// makeSnapshot names the database only when it's done, so nobody copies half of
// one.
func (pg *Postgres) makeSnapshot(ctx context.Context, name string, migrations fs.FS) error {
	draft := newName()
	_, err := pg.admin.Exec(ctx, "CREATE DATABASE "+draft)
	if err != nil {
		return err
	}
	// Does nothing once the draft has its new name.
	defer func() { _, _ = pg.admin.Exec(ctx, "DROP DATABASE IF EXISTS "+draft+" WITH (FORCE)") }()
	pool, err := pgxpool.New(ctx, pg.URL(draft))
	if err != nil {
		return err
	}
	err = migrate(ctx, pool, migrations, goose.MaxVersion)
	pool.Close() // Postgres renames no database in use
	if err != nil {
		return err
	}
	_, err = pg.admin.Exec(ctx, "ALTER DATABASE "+draft+" RENAME TO "+name)
	return err
}
