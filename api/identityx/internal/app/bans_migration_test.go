package app_test

import (
	"testing"

	"github.com/TrieOH/ts/kit/testdb"
	"github.com/pressly/goose/v3"
)

// TestBansMigration runs migration 033 up, down and up again, with a ban in
// effect: down opens what it closed.
func TestBansMigration(t *testing.T) {
	pool, sqlDB := openIsolatedDB(t, testdb.Postgres(t, "../../db/migrations"))
	ctx := t.Context()
	const dir = "../../db/migrations"
	migrate := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}
	listed := func(want int) {
		t.Helper()
		var projects, people, owned int
		err := pool.QueryRow(ctx, `SELECT (SELECT COUNT(*) FROM listed_projects), (SELECT COUNT(*) FROM active_humans),
			(SELECT COUNT(*) FROM project_agreements WHERE NOT exempt)`).Scan(&projects, &people, &owned)
		if err != nil || projects != want || people != want || owned != want {
			t.Errorf("%d projects, %d people, %d owners to accept, want %d (%v)", projects, people, owned, want, err)
		}
	}
	migrate("dialect", goose.SetDialect("postgres"))
	migrate("up to 32", goose.UpToContext(ctx, sqlDB, dir, 32))
	owner := mustQueryUUID(t, pool, `INSERT INTO actors (auth_method, password_hash, email, type) VALUES ('password', 'h', 'owner@test.dev', 'human') RETURNING id`)
	mustExec(t, pool, `INSERT INTO projects (owner_id, name, brand_slug) VALUES ($1, 'App', 'app')`, owner)
	migrate("up", goose.UpToContext(ctx, sqlDB, dir, 33))
	listed(1)
	mustExec(t, pool, `INSERT INTO bans (kind, actor_id, reason, banned_by) VALUES ('user', $1, 'x', $1)`, owner)
	listed(0)
	for _, bad := range []string{
		`INSERT INTO bans (kind, actor_id, reason, banned_by) VALUES ('project', $1, 'x', $1)`,
		`INSERT INTO bans (kind, reason, banned_by) VALUES ('user', 'x', $1)`,
		`INSERT INTO bans (kind, actor_id, reason, banned_by) VALUES ('user', $1, 'again', $1)`,
	} {
		if execErr(t, pool, bad, owner) == nil {
			t.Errorf("accepted: %s", bad)
		}
	}
	migrate("down", goose.DownToContext(ctx, sqlDB, dir, 32))
	listed(1)
	migrate("up again", goose.UpToContext(ctx, sqlDB, dir, 33))
	listed(1)
}
