package app_test

import (
	"strings"
	"testing"

	"github.com/TrieOH/ts/kit/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3"
)

func mustExec(t *testing.T, pool *pgxpool.Pool, query string, args ...any) {
	t.Helper()
	_, err := pool.Exec(t.Context(), query, args...)
	if err != nil {
		t.Fatalf("exec (%s): %v", query, err)
	}
}

func execErr(t *testing.T, pool *pgxpool.Pool, query string, args ...any) error {
	t.Helper()
	_, err := pool.Exec(t.Context(), query, args...)
	return err
}

// TestUnifiedHumanAccountsMigration exercises migration 027 against a real
// Postgres: it refuses to run (naming the merge script) while a scope holds
// duplicate human emails, builds the one-human-per-email index once they
// are merged, and its down restores the per-method index.
func TestUnifiedHumanAccountsMigration(t *testing.T) {
	adminPool := testdb.Postgres(t, "../../db/migrations")
	pool, sqlDB := openIsolatedDB(t, adminPool)
	ctx := t.Context()
	const dir = "../../db/migrations"

	err := goose.SetDialect("postgres")
	if err != nil {
		t.Fatalf("goose dialect: %v", err)
	}
	err = goose.UpToContext(ctx, sqlDB, dir, 26)
	if err != nil {
		t.Fatalf("goose up to 26: %v", err)
	}

	// Before 027: one account per method, so a password and a google
	// account share an email in the platform scope and in a project.
	ownerID := mustQueryUUID(t, pool,
		`INSERT INTO actors (auth_method, password_hash, email, type) VALUES ('password', 'h', 'Dup@Test.dev', 'human') RETURNING id`)
	mustExec(t, pool, `INSERT INTO actors (auth_method, email, type, verified_at) VALUES ('google', 'dup@test.dev', 'human', NOW())`)
	orgID := mustQueryUUID(t, pool, `INSERT INTO organizations (owner_id, name) VALUES ($1, 'Org') RETURNING id`, ownerID)
	projID := mustQueryUUID(t, pool,
		`INSERT INTO projects (organization_id, owner_id, name, brand_slug) VALUES ($1, $2, 'Proj', 'migproj') RETURNING id`, orgID, ownerID)
	mustExec(t, pool, `INSERT INTO actors (project_id, auth_method, password_hash, email, type) VALUES ($1, 'password', 'h', 'p@test.dev', 'human')`, projID)
	dupProjID := mustQueryUUID(t, pool,
		`INSERT INTO actors (project_id, auth_method, email, type) VALUES ($1, 'google', 'P@test.dev', 'human') RETURNING id`, projID)

	err = goose.UpContext(ctx, sqlDB, dir)
	if err == nil || !strings.Contains(err.Error(), "2 duplicate human") || !strings.Contains(err.Error(), "merge-duplicate-actors") {
		t.Fatalf("027 must refuse duplicates and name the merge script, got %v", err)
	}
	if v, _ := goose.GetDBVersionContext(ctx, sqlDB); v != 26 {
		t.Fatalf("a refused 027 must leave the schema at 26, got %d", v)
	}

	// Two identities of one provider on one actor are refused too.
	mustExec(t, pool, `DELETE FROM actors WHERE email IN ('dup@test.dev') AND auth_method = 'google'`)
	mustExec(t, pool, `DELETE FROM actors WHERE id = $1`, dupProjID)
	mustExec(t, pool, `INSERT INTO actor_external_identities (actor_id, provider, subject) VALUES ($1, 'google', 'a'), ($1, 'google', 'b')`, ownerID)
	err = goose.UpContext(ctx, sqlDB, dir)
	if err == nil || !strings.Contains(err.Error(), "more than one identity for the same provider") {
		t.Fatalf("027 must refuse duplicate provider identities, got %v", err)
	}
	mustExec(t, pool, `DELETE FROM actor_external_identities WHERE subject = 'b'`)

	err = goose.UpContext(ctx, sqlDB, dir)
	if err != nil {
		t.Fatalf("goose up to 27 once merged: %v", err)
	}

	// One human per email per scope, whatever the method or case.
	if execErr(t, pool, `INSERT INTO actors (auth_method, email, type) VALUES ('github', 'DUP@test.dev', 'human')`) == nil {
		t.Fatal("a second platform human with the same email must be refused")
	}
	if execErr(t, pool, `INSERT INTO actors (project_id, auth_method, email, type) VALUES ($1, 'google', 'p@TEST.dev', 'human')`, projID) == nil {
		t.Fatal("a second project human with the same email must be refused")
	}
	mustExec(t, pool, `INSERT INTO actors (project_id, auth_method, email, type) VALUES ($1, 'google', 'dup@test.dev', 'human')`, projID)
	mustExec(t, pool, `INSERT INTO actors (project_id, auth_method, email, type) VALUES ($1, 'api_key', 'svc@test.dev', 'service'), ($1, 'api_key', 'svc@test.dev', 'service')`, projID)
	if execErr(t, pool, `INSERT INTO actor_external_identities (actor_id, provider, subject) VALUES ($1, 'google', 'c')`, ownerID) == nil {
		t.Fatal("a second google identity on one actor must be refused")
	}
	mustExec(t, pool, `INSERT INTO actor_external_identities (actor_id, provider, subject) VALUES ($1, 'github', 'gh')`, ownerID)
	mustExec(t, pool, `INSERT INTO oauth_login_states (state, provider, expires_at, link_actor_id) VALUES ('s', 'google', NOW(), $1)`, ownerID)

	// Down restores the per-method index (the extra service row would
	// break it, so it goes first).
	mustExec(t, pool, `DELETE FROM actors WHERE email = 'svc@test.dev'`)
	err = goose.DownToContext(ctx, sqlDB, dir, 26)
	if err != nil {
		t.Fatalf("goose down to 26: %v", err)
	}
	mustExec(t, pool, `INSERT INTO actors (auth_method, email, type) VALUES ('google', 'dup@test.dev', 'human')`)
	if execErr(t, pool, `INSERT INTO actors (auth_method, email, type) VALUES ('google', 'DUP@test.dev', 'human')`) == nil {
		t.Fatal("down must restore uniq_email_per_scope_per_method")
	}
	if execErr(t, pool, `SELECT link_actor_id FROM oauth_login_states`) == nil {
		t.Fatal("down must drop oauth_login_states.link_actor_id")
	}

	// And up refuses again until the restored duplicate is merged.
	err = goose.UpContext(ctx, sqlDB, dir)
	if err == nil {
		t.Fatal("027 must refuse the duplicate created after down")
	}
}
