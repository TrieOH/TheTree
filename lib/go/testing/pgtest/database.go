package pgtest

import (
	"context"
	"strings"
	"testing"

	"github.com/TrieOH/ts/kit/config"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// maxConns is per pool, of the server's 300.
const maxConns = 10

// Database belongs to one test, and is dropped when it ends. What it doesn't
// have, its Pool does.
type Database struct {
	Pool *pgxpool.Pool
	Name string

	server *Postgres
	pools  []*pgxpool.Pool // Pool, and the ones of Hook
	timed  bool            // SetTime was called
}

// TB is a testing.TB, or a *rapid.T.
type TB interface {
	Helper()
	Fatalf(format string, args ...any)
}

func open(tb testing.TB, server *Postgres, name string) *Database {
	tb.Helper()
	pool, err := pgxpool.ParseConfig(server.URL(name))
	if err != nil {
		tb.Fatalf("pgtest: %v", err)
	}
	pool.MaxConns = maxConns
	db := &Database{Name: name, server: server}
	db.Pool = db.connect(tb, pool)
	return db
}

func (db *Database) connect(tb testing.TB, settings *pgxpool.Config) *pgxpool.Pool {
	tb.Helper()
	pool, err := pgxpool.NewWithConfig(context.Background(), settings)
	if err != nil {
		tb.Fatalf("pgtest: %v", err)
	}
	tb.Cleanup(pool.Close)
	db.pools = append(db.pools, pool)
	return pool
}

// URL is for code that connects by itself.
func (db *Database) URL() string { return db.server.URL(db.Name) }

// Config is for a backend, to open its own pool as in production.
func (db *Database) Config() config.Postgres {
	return config.Postgres{
		Host: db.server.Host, Port: db.server.Port("5432"), DB: db.Name, User: "postgres", Password: password,
		SSLMode: "disable", ChannelBinding: "disable", MaxConns: maxConns,
	}
}

// Copy makes another database with what this one has now. It closes this one's
// connections, because Postgres copies no database in use.
func (db *Database) Copy(tb testing.TB) *Database {
	tb.Helper()
	db.reset()
	_, err := db.server.admin.Exec(context.Background(), `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1`, db.Name)
	if err != nil {
		tb.Fatalf("pgtest: copy: %v", err)
	}
	return db.server.copyOf(tb, db.Name)
}

func (db *Database) reset() {
	for _, pool := range db.pools {
		pool.Reset()
	}
}

// Exec runs SQL that has to work, and says how many rows it changed.
func (db *Database) Exec(tb TB, sql string, args ...any) int64 {
	tb.Helper()
	tag, err := db.Pool.Exec(context.Background(), sql, args...)
	if err != nil {
		tb.Fatalf("%s: %v", sql, err)
	}
	return tag.RowsAffected()
}

// One reads the only value of the only row:
//
//	db.One[string](t, `SELECT name FROM forms WHERE id = $1`, id)
func (db *Database) One[T any](tb TB, sql string, args ...any) T {
	tb.Helper()
	all := db.All[T](tb, sql, args...)
	if len(all) != 1 {
		tb.Fatalf("%s: %d rows, want 1", sql, len(all))
	}
	return all[0]
}

// All reads the only value of each row.
func (db *Database) All[T any](tb TB, sql string, args ...any) []T {
	tb.Helper()
	rows, err := db.Pool.Query(context.Background(), sql, args...)
	if err != nil {
		tb.Fatalf("%s: %v", sql, err)
	}
	all, err := pgx.CollectRows(rows, pgx.RowTo[T])
	if err != nil {
		tb.Fatalf("%s: %v", sql, err)
	}
	return all
}

// Count is how many rows a table has, or how many match:
//
//	db.Count(t, "members WHERE role = $1", "admin")
func (db *Database) Count(tb TB, from string, args ...any) int {
	tb.Helper()
	return db.One[int](tb, "SELECT count(*) FROM "+from, args...)
}

// Clean empties the tables, and starts their sequences over.
func (db *Database) Clean(tb TB, tables ...string) {
	tb.Helper()
	db.Exec(tb, "TRUNCATE "+strings.Join(tables, ", ")+" RESTART IDENTITY CASCADE")
}
