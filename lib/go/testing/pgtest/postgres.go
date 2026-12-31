// Package pgtest is Postgres for tests, on boxd.
//
//	pg := pgtest.Start(t)
//	db := pg.Migrated(t, "../../db/migrations")
//	db.Exec(t, `INSERT INTO forms (name) VALUES ($1)`, "Signup")
//	db.Count(t, "forms")
package pgtest

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MintzyG/boxd"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const password = "postgres"

// Postgres is a container that every test shares. It stays up for the next run.
type Postgres struct {
	*boxd.Container

	admin *pgxpool.Pool
}

var shared = sync.OnceValues(func() (*Postgres, error) { return start() })

// Start finds the container, or starts it. Options get a container of their
// own, like another image. Without Docker the test is skipped, except in CI.
func Start(tb testing.TB, options ...boxd.Option) *Postgres {
	tb.Helper()
	if testing.Short() {
		tb.Skip("pgtest: skipped by -short")
	}
	run := shared
	if len(options) > 0 {
		run = func() (*Postgres, error) { return start(options...) }
	}
	pg, err := run()
	if errors.Is(err, boxd.ErrNoDocker) && os.Getenv("CI") == "" {
		tb.Skip(err)
	}
	if err != nil {
		tb.Fatalf("pgtest: %v", err)
	}
	return pg
}

func start(options ...boxd.Option) (*Postgres, error) {
	ctx := context.Background()
	container, err := boxd.Start(ctx, append([]boxd.Option{
		boxd.WithImage("postgres:19-alpine"),
		boxd.WithEnv("POSTGRES_PASSWORD", password),
		boxd.WithPort("5432"),
		boxd.WithTmpfs("/var/lib/postgresql"),
		boxd.WithCmd("-c", "fsync=off", "-c", "synchronous_commit=off", "-c", "full_page_writes=off", "-c", "max_connections=300"),
		boxd.WithWait(answers{}),
		boxd.WithReuse(),
	}, options...)...)
	if err != nil {
		return nil, err
	}
	pg := &Postgres{Container: container}
	pg.admin, err = pgxpool.New(ctx, pg.URL("postgres"))
	if err != nil {
		return nil, err
	}
	return pg, pg.dropOld(ctx)
}

// answers waits for a real answer: the port opens before Postgres is ready.
type answers struct{}

func (answers) Wait(ctx context.Context, c *boxd.Container) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for {
		conn, err := pgx.Connect(ctx, (&Postgres{Container: c}).URL("postgres"))
		if err == nil {
			return conn.Close(ctx)
		}
		if ctx.Err() != nil {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// URL is how to connect to one of its databases.
func (pg *Postgres) URL(database string) string {
	return fmt.Sprintf("postgres://postgres:%s@%s/%s?sslmode=disable", password, net.JoinHostPort(pg.Host, pg.Port("5432")), database)
}

// Empty makes an empty database, only for this test.
func (pg *Postgres) Empty(tb testing.TB) *Database {
	tb.Helper()
	return pg.copyOf(tb, "template1")
}

// Migrated makes a database with a folder's migrations, only for this test. They
// run once: every test gets a copy of the result.
func (pg *Postgres) Migrated(tb testing.TB, folder string) *Database {
	tb.Helper()
	snapshot, err := pg.snapshot(context.Background(), folder)
	if err != nil {
		tb.Fatalf("pgtest: %s: %v", folder, err)
	}
	return pg.copyOf(tb, snapshot)
}

func (pg *Postgres) copyOf(tb testing.TB, database string) *Database {
	tb.Helper()
	ctx := context.Background() // the test's own ends before its cleanups
	name := newName()
	_, err := pg.admin.Exec(ctx, "CREATE DATABASE "+name+" TEMPLATE "+database)
	if err != nil {
		tb.Fatalf("pgtest: %v", err)
	}
	tb.Cleanup(func() { _, _ = pg.admin.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)") })
	return open(tb, pg, name)
}

// newName starts with the time, for dropOld.
func newName() string {
	return fmt.Sprintf("test_%d_%s", time.Now().Unix(), strings.ToLower(rand.Text()[:8]))
}

// dropOld drops the databases that killed runs left an hour ago or more.
func (pg *Postgres) dropOld(ctx context.Context) error {
	rows, err := pg.admin.Query(ctx, `SELECT datname FROM pg_database
		WHERE datname LIKE 'test\_%' AND split_part(datname, '_', 2)::bigint < $1`, time.Now().Add(-time.Hour).Unix())
	if err != nil {
		return err
	}
	old, err := pgx.CollectRows(rows, pgx.RowTo[string])
	for _, name := range old {
		_, _ = pg.admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)") // another run may be on it too
	}
	return err
}
