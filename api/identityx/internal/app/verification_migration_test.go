package app_test

import (
	"testing"

	"github.com/TrieOH/ts/kit/testdb"
	"github.com/pressly/goose/v3"
)

// TestVerificationMigration runs migration 034 over a database with projects
// in it, and back.
func TestVerificationMigration(t *testing.T) {
	pool, sqlDB := openIsolatedDB(t, testdb.Postgres(t, "../../db/migrations"))
	ctx := t.Context()
	const dir = "../../db/migrations"
	migrate := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}
	count := func(sql string, want int) {
		t.Helper()
		var n int
		err := pool.QueryRow(ctx, sql).Scan(&n)
		if err != nil || n != want {
			t.Errorf("%s: %d, want %d (%v)", sql, n, want, err)
		}
	}
	migrate("dialect", goose.SetDialect("postgres"))
	migrate("up to 33", goose.UpToContext(ctx, sqlDB, dir, 33))
	owner := mustQueryUUID(t, pool, `INSERT INTO actors (auth_method, password_hash, email, type) VALUES ('password', 'h', 'owner@test.dev', 'human') RETURNING id`)
	mustExec(t, pool, `
		INSERT INTO projects (owner_id, name, brand_slug, support_email) VALUES
			($1, 'Active', 'active', 'help@test.dev'), ($1, 'Deleted', 'deleted', 'd@test.dev'), ($1, 'Paused', 'paused', 'p@test.dev')`, owner)
	mustExec(t, pool, `UPDATE projects SET deleted_at = NOW() WHERE name = 'Deleted'`)
	mustExec(t, pool, `UPDATE projects SET deactivated_at = NOW() WHERE name = 'Paused'`)
	mustExec(t, pool, `INSERT INTO action_tokens (jti, purpose, actor_id, expires_at) VALUES (uuidv7(), 'email_verify', $1, NOW() + INTERVAL '1 hour')`, owner)

	graced := `SELECT COUNT(*) FROM project_verifications v JOIN projects p ON p.id = v.project_id
		WHERE v.grace_reason = 'existing_project'
		  AND v.grace_ends_at BETWEEN NOW() + INTERVAL '59 days 23 hours' AND NOW() + INTERVAL '60 days'
		  AND NOT v.verified AND v.grace_told_at IS NULL`
	check := func() {
		t.Helper()
		count(graced, 2)
		count(`SELECT COUNT(*) FROM project_verifications v JOIN projects p ON p.id = v.project_id WHERE p.name = 'Deleted'`, 0)
		count(`SELECT COUNT(*) FROM listed_projects WHERE NOT verified`, 1)
		count(`SELECT COUNT(*) FROM verified_projects`, 0)
		// Nobody confirmed the address it had.
		count(`SELECT COUNT(*) FROM projects WHERE support_email_confirmed_at IS NOT NULL OR data_protection_email IS NOT NULL`, 0)
	}
	migrate("up", goose.UpToContext(ctx, sqlDB, dir, 34))
	check()

	// One made afterwards has no grace.
	mustExec(t, pool, `INSERT INTO projects (owner_id, name, brand_slug) VALUES ($1, 'New', 'new')`, owner)
	count(`SELECT COUNT(*) FROM project_verifications v JOIN projects p ON p.id = v.project_id WHERE p.name = 'New'`, 0)
	for _, bad := range []string{
		`UPDATE projects SET support_email_confirmed_at = NOW() WHERE support_email IS NULL`,
		`UPDATE projects SET data_protection_name = 'Ana'`,
		`UPDATE project_verifications SET grace_ends_at = NULL`,
		`UPDATE project_verifications SET grace_reason = 'other'`,
	} {
		if execErr(t, pool, bad) == nil {
			t.Errorf("accepted: %s", bad)
		}
	}

	mustExec(t, pool, `INSERT INTO action_tokens (jti, purpose, actor_id, expires_at) VALUES (uuidv7(), 'support_email_confirm', $1, NOW())`, owner)
	mustExec(t, pool, `UPDATE projects SET support_email_confirmed_at = NOW(), data_protection_name = 'Ana', data_protection_email = 'p@test.dev' WHERE name = 'Active'`)
	mustExec(t, pool, `DELETE FROM projects WHERE name = 'New'`)
	migrate("down", goose.DownToContext(ctx, sqlDB, dir, 33))
	count(`SELECT COUNT(*) FROM listed_projects`, 1)
	count(`SELECT COUNT(*) FROM action_tokens`, 1)
	count(`SELECT COUNT(*) FROM projects WHERE support_email = 'help@test.dev'`, 1)
	if execErr(t, pool, `INSERT INTO action_tokens (jti, purpose, actor_id, expires_at) VALUES (uuidv7(), 'support_email_confirm', $1, NOW())`, owner) == nil {
		t.Error("down kept the new purpose")
	}
	migrate("up again", goose.UpToContext(ctx, sqlDB, dir, 34))
	check()
}
