package db_test

import (
	"testing"

	"lib/testing/pgtest"
)

// TestBansMigration runs migration 033 up, down and up again, with a ban in
// effect: down opens what it closed.
func TestBansMigration(t *testing.T) {
	db := pgtest.Start(t).Empty(t)
	pool := db.Pool
	ctx := t.Context()
	listed := func(want int) {
		t.Helper()
		var projects, people, owned int
		err := pool.QueryRow(ctx, `SELECT (SELECT COUNT(*) FROM listed_projects), (SELECT COUNT(*) FROM active_humans),
			(SELECT COUNT(*) FROM project_agreements WHERE NOT exempt)`).Scan(&projects, &people, &owned)
		if err != nil || projects != want || people != want || owned != want {
			t.Errorf("%d projects, %d people, %d owners to accept, want %d (%v)", projects, people, owned, want, err)
		}
	}
	db.MigrateTo(t, "migrations", 32)
	owner := mustQueryUUID(t, pool, `INSERT INTO actors (auth_method, password_hash, email, type) VALUES ('password', 'h', 'owner@test.dev', 'human') RETURNING id`)
	mustExec(t, pool, `INSERT INTO projects (owner_id, name, brand_slug) VALUES ($1, 'App', 'app')`, owner)
	db.MigrateTo(t, "migrations", 33)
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
	db.MigrateTo(t, "migrations", 32)
	listed(1)
	db.MigrateTo(t, "migrations", 33)
	listed(1)
}
