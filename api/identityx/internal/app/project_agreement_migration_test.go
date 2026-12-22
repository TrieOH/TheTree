package app_test

import (
	"testing"

	"github.com/TrieOH/ts/kit/testdb"
	"github.com/pressly/goose/v3"
)

// TestProjectAgreementMigration runs migration 032 over a database with
// projects in it, and back.
func TestProjectAgreementMigration(t *testing.T) {
	pool, sqlDB := openIsolatedDB(t, testdb.Postgres(t, "../../db/migrations"))
	ctx := t.Context()
	const dir = "../../db/migrations"
	mustMigrate := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}
	mustMigrate("dialect", goose.SetDialect("postgres"))
	mustMigrate("up to 31", goose.UpToContext(ctx, sqlDB, dir, 31))

	owner := mustQueryUUID(t, pool, `INSERT INTO actors (auth_method, password_hash, email, type) VALUES ('password', 'h', 'owner@test.dev', 'human') RETURNING id`)
	mustExec(t, pool, `
		INSERT INTO projects (owner_id, name, brand_slug, deleted_at, deactivated_at) VALUES
			($1, 'Active', 'active', NULL, NULL), ($1, 'Deleted', 'deleted', NOW(), NULL), ($1, 'Paused', 'paused', NULL, NOW())`, owner)
	mustMigrate("up", goose.UpToContext(ctx, sqlDB, dir, 32))

	count := func(sql string, want int) {
		t.Helper()
		var n int
		err := pool.QueryRow(ctx, sql).Scan(&n)
		if err != nil || n != want {
			t.Errorf("%s: %d, want %d (%v)", sql, n, want, err)
		}
	}
	count(`SELECT COUNT(*) FROM projects WHERE agreement_migrated_at IS NOT NULL AND name IN ('Active', 'Paused')`, 2)
	count(`SELECT COUNT(*) FROM projects WHERE agreement_migrated_at IS NOT NULL AND name = 'Deleted'`, 0)
	// Nothing is made up about them.
	count(`SELECT COUNT(*) FROM legal_acceptances`, 0)
	count(`SELECT COUNT(*) FROM project_legal_identities`, 0)
	count(`SELECT COUNT(*) FROM projects WHERE support_email IS NOT NULL OR description <> '' OR show_on_profile`, 0)
	// One made afterwards isn't covered.
	mustExec(t, pool, `INSERT INTO projects (owner_id, name, brand_slug) VALUES ($1, 'New', 'new')`, owner)
	count(`SELECT COUNT(*) FROM project_agreements WHERE accepted_major = 1 AND signed_major = 0`, 1)
	count(`SELECT COUNT(*) FROM project_agreements WHERE accepted_major = 0`, 1)

	insert := `INSERT INTO legal_documents (kind, project_id, major, revision, change, summary, content, content_hash, effective_at)
		VALUES ('project_agreement', $1, 1, 0, 'major', 's', 'c', 'h', NOW()) RETURNING id`
	project := mustQueryUUID(t, pool, `SELECT id FROM projects WHERE name = 'New'`)
	if execErr(t, pool, insert, project) == nil {
		t.Error("a project can't have an agreement of its own")
	}
	doc := mustQueryUUID(t, pool, insert, nil)
	mustExec(t, pool, `INSERT INTO legal_acceptances (actor_id, document_id, content_hash, source) VALUES ($1, $2, 'h', 'ownership_transfer')`, owner, doc)
	mustExec(t, pool, `INSERT INTO legal_notices (document_id, purpose) VALUES ($1, 'reminder')`, doc)
	mustExec(t, pool, `INSERT INTO legal_notice_recipients (document_id, purpose, actor_id) VALUES ($1, 'reminder', $2)`, doc, owner)
	mustExec(t, pool, `INSERT INTO legal_documents (kind, major, revision, change, summary, content, content_hash, effective_at)
		VALUES ('terms', 1, 0, 'major', 's', 'c', 'h', NOW())`)
	mustExec(t, pool, `INSERT INTO ownership_transfers (project_id, from_owner_id, to_owner_id, expires_at) VALUES ($1, $2, $2, NOW())`, project, owner)

	mustMigrate("down", goose.DownToContext(ctx, sqlDB, dir, 31))
	count(`SELECT COUNT(*) FROM legal_documents`, 1)
	count(`SELECT COUNT(*) FROM legal_acceptances`, 0)
	count(`SELECT COUNT(*) FROM deliverable_legal_notices`, 0)
	if execErr(t, pool, `DELETE FROM legal_documents`) == nil {
		t.Error("down must leave the immutability trigger on")
	}
	mustMigrate("up again", goose.UpToContext(ctx, sqlDB, dir, 32))
	count(`SELECT COUNT(*) FROM projects WHERE agreement_migrated_at IS NOT NULL`, 3)
}
