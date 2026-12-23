package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"wspr/db"
	"wspr/internal/config"
	"wspr/internal/problems"

	libconfig "github.com/TrieOH/ts/kit/config"
	"github.com/TrieOH/ts/kit/database"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// runMigrate is for whoever hosts WSPR with only this program. Our own
// deploys use `just migrate wspr`, which leaves the database the same.
func runMigrate(ctx context.Context) error {
	cfg := libconfig.Load[config.Config]()
	pool, err := database.Connect(ctx, libconfig.DBConnectionConfig(cfg.Postgres), problems.Constraints())
	if err != nil {
		return err
	}
	defer database.CloseDB(pool)
	applied, err := migrate(ctx, pool)
	if err != nil {
		return err
	}
	if applied == 0 {
		fmt.Fprintln(os.Stderr, "The database is already up to date.")
		return nil
	}
	fmt.Fprintf(os.Stderr, "The database is ready (%d changes applied).\n", applied)
	return nil
}

// migrate applies the migrations the database doesn't have, and counts them.
func migrate(ctx context.Context, pool *pgxpool.Pool) (applied int, err error) {
	files, err := fs.Sub(db.Migrations, "migrations")
	if err != nil {
		return 0, err
	}
	conn := stdlib.OpenDBFromPool(pool)
	defer func() { err = errors.Join(err, conn.Close()) }()
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, files)
	if err != nil {
		return 0, err
	}
	results, err := provider.Up(ctx)
	return len(results), err
}
