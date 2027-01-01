package db_test

import (
	"testing"

	"lib/testing/pgtest"
)

// TestLegalLanguagesMigration runs migration 035 over a database with a
// document that somebody accepted, and back.
func TestLegalLanguagesMigration(t *testing.T) {
	db := pgtest.Start(t).Empty(t)
	pool := db.Pool
	ctx := t.Context()
	db.MigrateTo(t, "migrations", 34)

	doc := mustQueryUUID(t, pool, `INSERT INTO legal_documents (kind, major, revision, change, summary, content, content_hash, effective_at)
		VALUES ('terms', 1, 0, 'major', 's', 'c', 'h', NOW()) RETURNING id`)
	mustExec(t, pool, `INSERT INTO legal_acceptances (actor_id, document_id, content_hash, source) VALUES (uuidv7(), $1, 'h', 'sign_up')`, doc)
	count := func(sql string, want int) {
		t.Helper()
		var n int
		err := pool.QueryRow(ctx, sql).Scan(&n)
		if err != nil || n != want {
			t.Errorf("%s: %d, want %d (%v)", sql, n, want, err)
		}
	}

	db.MigrateTo(t, "migrations", 35)
	count(`SELECT COUNT(*) FROM legal_acceptances WHERE language = 'pt'`, 1)
	db.MigrateTo(t, "migrations", 34)
	count(`SELECT COUNT(*) FROM legal_documents`, 1)
	count(`SELECT COUNT(*) FROM legal_acceptances`, 1)
	if execErr(t, pool, `UPDATE legal_acceptances SET content_hash = 'x'`) == nil {
		t.Error("down must leave the append-only trigger on")
	}
	db.MigrateTo(t, "migrations", 35)
	if execErr(t, pool, `UPDATE legal_acceptances SET language = 'en'`) == nil {
		t.Error("the language can't change")
	}
	if execErr(t, pool, `INSERT INTO legal_document_translations (document_id, language, summary, content, content_hash) VALUES ($1, 'en', 's', 'c', 'h')`, doc) == nil {
		t.Error("a language can't join a published version")
	}
}
