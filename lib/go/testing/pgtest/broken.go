package pgtest

import (
	"context"
	"net"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Broken is a pool whose every query fails with err, for tests of what
// happens when the database is down, or of code that mustn't reach it. It
// needs no Postgres, so it runs in -short mode too.
func Broken(tb testing.TB, err error) *pgxpool.Pool {
	tb.Helper()
	config, configErr := pgxpool.ParseConfig("postgres://localhost/broken?sslmode=disable")
	if configErr != nil {
		tb.Fatalf("pgtest: %v", configErr)
	}
	config.ConnConfig.DialFunc = func(context.Context, string, string) (net.Conn, error) { return nil, err }
	config.ConnConfig.LookupFunc = func(context.Context, string) ([]string, error) { return []string{"127.0.0.1"}, nil }
	pool, configErr := pgxpool.NewWithConfig(context.Background(), config)
	if configErr != nil {
		tb.Fatalf("pgtest: %v", configErr)
	}
	tb.Cleanup(pool.Close)
	return pool
}
