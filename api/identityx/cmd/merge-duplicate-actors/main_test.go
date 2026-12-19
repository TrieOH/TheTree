package main

import (
	"bytes"
	"context"
	"database/sql"
	"strings"
	"testing"
	"uuid"

	"github.com/TrieOH/ts/kit/testdb"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

const (
	identityxMigrations = "../../db/migrations"
	univentsMigrations  = "../../../univents/db/migrations"
)

// isolatedDB creates a throwaway database on the test server and migrates
// it to version (0 = latest).
func isolatedDB(t *testing.T, admin *pgxpool.Pool, prefix, dir string, version int64) (*pgxpool.Pool, *sql.DB, *pgx.ConnConfig) {
	t.Helper()
	ctx := t.Context()
	name := prefix + strings.ReplaceAll(uuid.New().String(), "-", "")[:12]
	_, err := admin.Exec(ctx, "CREATE DATABASE "+name)
	if err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
	cfg := admin.Config().Copy()
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("connect %s: %v", name, err)
	}
	sqlDB := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() {
		_ = sqlDB.Close()
		pool.Close()
		_, _ = admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	})
	goose.SetLogger(goose.NopLogger())
	err = goose.SetDialect("postgres")
	if err != nil {
		t.Fatal(err)
	}
	if version > 0 {
		err = goose.UpToContext(ctx, sqlDB, dir, version)
	} else {
		err = goose.UpContext(ctx, sqlDB, dir)
	}
	if err != nil {
		t.Fatalf("migrate %s: %v", name, err)
	}
	return pool, sqlDB, cfg.ConnConfig.Copy()
}

func qid(t *testing.T, pool *pgxpool.Pool, query string, args ...any) string {
	t.Helper()
	var id string
	err := pool.QueryRow(t.Context(), query, args...).Scan(&id)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return id
}

func exec(t *testing.T, pool *pgxpool.Pool, query string, args ...any) {
	t.Helper()
	_, err := pool.Exec(t.Context(), query, args...)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func count(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var n int
	err := pool.QueryRow(t.Context(), query, args...).Scan(&n)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

type seeded struct {
	project string
	// project group A: password verified late (pwLate), google verified
	// early (gEarly, the survivor), both with profiles and a google
	// identity each.
	pwLate, gEarly string
	// project group B: unverified password (pwUnverified) + verified
	// google (gB, the survivor).
	pwUnverified, gB string
	// platform group C: two unverified passwords, oldest survives.
	cOld, cNew, org string
	edition         string
}

// seedIdentityX builds the production shape at migration 026: password and
// google accounts sharing an email in one scope.
func seedIdentityX(t *testing.T, pool *pgxpool.Pool) seeded {
	t.Helper()
	var s seeded
	s.cOld = qid(t, pool, `INSERT INTO actors (auth_method, password_hash, email, type, created_at) VALUES ('password', 'c-old', 'c@test.dev', 'human', NOW() - INTERVAL '10 days') RETURNING id::text`)
	s.cNew = qid(t, pool, `INSERT INTO actors (auth_method, password_hash, email, type, created_at) VALUES ('google', NULL, 'C@test.dev', 'human', NOW() - INTERVAL '5 days') RETURNING id::text`)
	s.org = qid(t, pool, `INSERT INTO organizations (owner_id, name) VALUES ($1, 'Org') RETURNING id::text`, s.cNew)
	exec(t, pool, `INSERT INTO org_members (organization_id, actor_id, role) VALUES ($1, $2, 'owner'), ($1, $3, 'member')`, s.org, s.cNew, s.cOld)
	s.project = qid(t, pool, `INSERT INTO projects (organization_id, owner_id, name, brand_slug) VALUES ($1, $2, 'Univents', 'univents') RETURNING id::text`, s.org, s.cNew)

	s.pwLate = qid(t, pool, `INSERT INTO actors (project_id, auth_method, password_hash, email, type, created_at, verified_at, last_login_at, metadata)
        VALUES ($1, 'password', 'pw-late-hash', 'a@test.dev', 'human', NOW() - INTERVAL '9 days', NOW() - INTERVAL '1 day', NOW() - INTERVAL '1 hour', '{"from":"pw","shared":"pw"}') RETURNING id::text`, s.project)
	s.gEarly = qid(t, pool, `INSERT INTO actors (project_id, auth_method, email, type, created_at, verified_at, metadata)
        VALUES ($1, 'google', 'a@test.dev', 'human', NOW() - INTERVAL '8 days', NOW() - INTERVAL '8 days', '{"shared":"g"}') RETURNING id::text`, s.project)
	exec(t, pool, `INSERT INTO actor_external_identities (actor_id, provider, subject) VALUES ($1, 'google', 'g-early'), ($2, 'google', 'g-other')`, s.gEarly, s.pwLate)
	exec(t, pool, `INSERT INTO profiles (actor_id, handle, visibility, profile) VALUES ($1, 'keep-me', 'public', '{}'), ($2, 'drop-me', 'public', '{}')`, s.gEarly, s.pwLate)

	s.pwUnverified = qid(t, pool, `INSERT INTO actors (project_id, auth_method, password_hash, email, type, created_at)
        VALUES ($1, 'password', 'squatter-hash', 'b@test.dev', 'human', NOW() - INTERVAL '7 days') RETURNING id::text`, s.project)
	s.gB = qid(t, pool, `INSERT INTO actors (project_id, auth_method, email, type, created_at, verified_at)
        VALUES ($1, 'google', 'b@test.dev', 'human', NOW() - INTERVAL '6 days', NOW() - INTERVAL '6 days') RETURNING id::text`, s.project)
	exec(t, pool, `INSERT INTO actor_external_identities (actor_id, provider, subject) VALUES ($1, 'google', 'g-b')`, s.gB)
	exec(t, pool, `INSERT INTO profiles (actor_id, handle, visibility, profile) VALUES ($1, 'moves-over', 'public', '{}')`, s.pwUnverified)

	// Not a duplicate: untouched.
	exec(t, pool, `INSERT INTO actors (project_id, auth_method, password_hash, email, type) VALUES ($1, 'password', 'h', 'solo@test.dev', 'human')`, s.project)
	return s
}

// seedUnivents points Univents rows at the secondaries.
func seedUnivents(t *testing.T, pool *pgxpool.Pool, s *seeded) {
	t.Helper()
	event := qid(t, pool, `INSERT INTO events (owner_id, full_name, slug) VALUES ($1, 'Event', 'event') RETURNING id::text`, s.pwLate)
	exec(t, pool, `INSERT INTO event_members (event_id, user_id, role) VALUES ($1, $2, 'owner'), ($1, $3, 'staff')`, event, s.pwLate, s.gEarly)
	s.edition = qid(t, pool, `INSERT INTO editions (event_id, edition_name, slug, starts_at, ends_at, created_by)
        VALUES ($1, 'E1', 'e1', NOW(), NOW() + INTERVAL '1 day', $2) RETURNING id::text`, event, s.pwLate)
	ticket := qid(t, pool, `INSERT INTO ticket_types (edition_id, name) VALUES ($1, 'Free') RETURNING id::text`, s.edition)
	exec(t, pool, `INSERT INTO registrations (edition_id, ticket_type_id, purchaser_id, attendee_user_id, attendee_email, attendee_name, status)
        VALUES ($1, $2, $3, $3, 'a@test.dev', 'A', 'confirmed'), ($1, $2, $4, $4, 'b@test.dev', 'B', 'confirmed')`, s.edition, ticket, s.pwLate, s.pwUnverified)
}

func connect(t *testing.T, cfg *pgx.ConnConfig) *pgx.Conn {
	t.Helper()
	c, err := pgx.ConnectConfig(t.Context(), cfg.Copy())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(context.Background()) })
	return c
}

func TestMergeDuplicateActors(t *testing.T) {
	admin := testdb.Postgres(t, identityxMigrations)
	idxPool, idxSQL, idxURL := isolatedDB(t, admin, "mergeidx_", identityxMigrations, 26)
	uniPool, _, uniURL := isolatedDB(t, admin, "mergeuni_", univentsMigrations, 0)
	s := seedIdentityX(t, idxPool)
	seedUnivents(t, uniPool, &s)
	ctx := t.Context()

	// Dry run: the plan is printed and nothing changes.
	var out bytes.Buffer
	rep, err := Run(ctx, connect(t, idxURL), connect(t, uniURL), Options{}, &out)
	assertDryRun(t, rep, err, &out, s, idxPool, uniPool)

	// The project filter limits the run to one scope.
	out.Reset()
	rep, err = Run(ctx, connect(t, idxURL), connect(t, uniURL), Options{Project: s.project}, &out)
	if err != nil || len(rep.Groups) != 2 {
		t.Fatalf("project filter: %v groups=%d", err, len(rep.Groups))
	}

	// Apply.
	out.Reset()
	rep, err = Run(ctx, connect(t, idxURL), connect(t, uniURL), Options{Apply: true}, &out)
	if err != nil || !rep.Applied {
		t.Fatalf("apply: %v\n%s", err, out.String())
	}

	// IdentityX: survivors kept, secondaries gone, one human per email.
	assertIdentityXMerged(t, idxPool, s)

	// Univents: every reference now points at the survivor.
	assertUniventsMerged(t, uniPool, s)

	// Migration 027 now runs.
	err = goose.UpContext(ctx, idxSQL, identityxMigrations)
	if err != nil {
		t.Fatalf("027 after the merge: %v", err)
	}

	// A rerun finds nothing to do.
	out.Reset()
	rep, err = Run(ctx, connect(t, idxURL), connect(t, uniURL), Options{Apply: true}, &out)
	if err != nil || len(rep.Groups) != 0 {
		t.Fatalf("rerun: %v groups=%d", err, len(rep.Groups))
	}
}

func assertDryRun(t *testing.T, rep *Report, err error, out *bytes.Buffer, s seeded, idxPool, uniPool *pgxpool.Pool) {
	t.Helper()
	if err != nil {
		t.Fatalf("dry run: %v\n%s", err, out.String())
	}
	if rep.Applied || len(rep.Groups) != 3 {
		t.Fatalf("dry run: applied=%v groups=%d\n%s", rep.Applied, len(rep.Groups), out.String())
	}
	for _, want := range []string{"DRY RUN", "keep   " + s.gEarly, "merge  " + s.pwLate, "earliest verified", "none verified: earliest created", "takes the one of verified " + s.pwLate, "rolled back"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("dry run output lacks %q:\n%s", want, out.String())
		}
	}
	if n := count(t, idxPool, `SELECT count(*) FROM actors`); n != 7 {
		t.Fatalf("dry run changed identityx: %d actors", n)
	}
	if n := count(t, uniPool, `SELECT count(*) FROM registrations WHERE purchaser_id = $1`, s.pwLate); n != 1 {
		t.Fatal("dry run changed univents")
	}
}

func assertIdentityXMerged(t *testing.T, idxPool *pgxpool.Pool, s seeded) {
	t.Helper()
	ctx := t.Context()
	for _, gone := range []string{s.pwLate, s.pwUnverified, s.cNew} {
		if count(t, idxPool, `SELECT count(*) FROM actors WHERE id = $1`, gone) != 0 {
			t.Fatalf("secondary %s survived", gone)
		}
	}
	if n := count(t, idxPool, `SELECT count(*) FROM (SELECT 1 FROM actors WHERE type = 'human' GROUP BY LOWER(email), project_id HAVING count(*) > 1) d`); n != 0 {
		t.Fatalf("%d duplicate groups remain", n)
	}
	var hash *string
	var meta string
	err := idxPool.QueryRow(ctx, `SELECT password_hash, metadata::text FROM actors WHERE id = $1`, s.gEarly).Scan(&hash, &meta)
	if err != nil || hash == nil || *hash != "pw-late-hash" {
		t.Fatalf("survivor must take the verified secondary's password, got %v %v", hash, err)
	}
	if !strings.Contains(meta, `"shared": "g"`) || !strings.Contains(meta, `"from": "pw"`) {
		t.Fatalf("metadata must merge with survivor keys winning, got %s", meta)
	}
	if count(t, idxPool, `SELECT count(*) FROM actors WHERE id = $1 AND password_hash IS NULL`, s.gB) != 1 {
		t.Fatal("an unverified secondary's password must never be carried over")
	}
	if count(t, idxPool, `SELECT count(*) FROM actors WHERE id = $1 AND last_login_at IS NOT NULL`, s.gEarly) != 1 {
		t.Fatal("last_login_at must carry the latest sign-in")
	}
	if count(t, idxPool, `SELECT count(*) FROM actor_external_identities WHERE actor_id = $1`, s.gEarly) != 1 ||
		count(t, idxPool, `SELECT count(*) FROM actor_external_identities WHERE subject = 'g-other'`) != 0 {
		t.Fatal("a second google identity must be dropped in favour of the survivor's")
	}
	if count(t, idxPool, `SELECT count(*) FROM profiles WHERE actor_id = $1 AND handle = 'keep-me'`, s.gEarly) != 1 ||
		count(t, idxPool, `SELECT count(*) FROM profiles WHERE handle = 'drop-me'`) != 0 {
		t.Fatal("the survivor's profile must win")
	}
	if count(t, idxPool, `SELECT count(*) FROM profiles WHERE actor_id = $1 AND handle = 'moves-over'`, s.gB) != 1 {
		t.Fatal("a secondary's profile must move to a survivor without one")
	}
	if count(t, idxPool, `SELECT count(*) FROM organizations WHERE id = $1 AND owner_id = $2`, s.org, s.cOld) != 1 ||
		count(t, idxPool, `SELECT count(*) FROM projects WHERE owner_id = $1`, s.cOld) != 1 {
		t.Fatal("ownership must move to the survivor")
	}
	if count(t, idxPool, `SELECT count(*) FROM org_members WHERE organization_id = $1`, s.org) != 1 {
		t.Fatal("clashing memberships must collapse to the survivor's")
	}
}

func assertUniventsMerged(t *testing.T, uniPool *pgxpool.Pool, s seeded) {
	t.Helper()
	if count(t, uniPool, `SELECT count(*) FROM registrations WHERE purchaser_id = $1 AND attendee_user_id = $1`, s.gEarly) != 1 ||
		count(t, uniPool, `SELECT count(*) FROM registrations WHERE attendee_user_id = $1`, s.gB) != 1 ||
		count(t, uniPool, `SELECT count(*) FROM events WHERE owner_id = $1`, s.gEarly) != 1 ||
		count(t, uniPool, `SELECT count(*) FROM editions WHERE created_by = $1`, s.gEarly) != 1 {
		t.Fatal("univents references must move to the survivor")
	}
	if count(t, uniPool, `SELECT count(*) FROM event_members WHERE user_id = $1 AND deleted_at IS NULL`, s.gEarly) != 1 ||
		count(t, uniPool, `SELECT count(*) FROM event_members WHERE user_id = $1`, s.pwLate) != 0 {
		t.Fatal("a clashing event membership must be soft-deleted onto the survivor")
	}
}

// Two active registrations for one edition need a person: the run stops,
// names the clash, and changes nothing in either database.
func TestMergeStopsOnUniventsClash(t *testing.T) {
	admin := testdb.Postgres(t, identityxMigrations)
	idxPool, _, idxURL := isolatedDB(t, admin, "mergeidx_", identityxMigrations, 26)
	uniPool, _, uniURL := isolatedDB(t, admin, "mergeuni_", univentsMigrations, 0)
	s := seedIdentityX(t, idxPool)
	seedUnivents(t, uniPool, &s)
	ticket := qid(t, uniPool, `SELECT id::text FROM ticket_types LIMIT 1`)
	exec(t, uniPool, `INSERT INTO registrations (edition_id, ticket_type_id, purchaser_id, attendee_user_id, attendee_email, attendee_name, status)
        VALUES ($1, $2, $3, $3, 'a2@test.dev', 'A2', 'confirmed')`, s.edition, ticket, s.gEarly)

	var out bytes.Buffer
	_, err := Run(t.Context(), connect(t, idxURL), connect(t, uniURL), Options{Apply: true}, &out)
	if err == nil || !strings.Contains(err.Error(), "univents.registrations.attendee_user_id") || !strings.Contains(err.Error(), "resolve it by hand") {
		t.Fatalf("want a registration clash, got %v", err)
	}
	if count(t, idxPool, `SELECT count(*) FROM actors`) != 7 || count(t, uniPool, `SELECT count(*) FROM registrations WHERE purchaser_id = $1`, s.pwLate) != 1 {
		t.Fatal("a stopped run must change nothing")
	}
}

func TestRunMainRequiresBothDatabases(t *testing.T) {
	err := runMain(t.Context(), "", "", false, Options{}, &bytes.Buffer{})
	if err == nil {
		t.Fatal("want an error without -identityx")
	}
	err = runMain(t.Context(), "postgres://x", "", false, Options{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "-skip-univents") {
		t.Fatalf("want univents required, got %v", err)
	}
}

// Production is behind this branch (at 020 when the merge was written): the
// merge follows the live schema's foreign keys, so it also runs before
// 021-026.
func TestMergeAtMigration020(t *testing.T) {
	admin := testdb.Postgres(t, identityxMigrations)
	idxPool, idxSQL, idxCfg := isolatedDB(t, admin, "mergeidx_", identityxMigrations, 20)
	pw := qid(t, idxPool, `INSERT INTO actors (auth_method, password_hash, email, type, verified_at) VALUES ('password', 'h', 'old@test.dev', 'human', NOW()) RETURNING id::text`)
	g := qid(t, idxPool, `INSERT INTO actors (auth_method, email, type, verified_at) VALUES ('google', 'old@test.dev', 'human', NOW() - INTERVAL '1 day') RETURNING id::text`)
	exec(t, idxPool, `INSERT INTO actor_profiles (actor_id, handle) VALUES ($1, 'old-pw')`, pw)
	exec(t, idxPool, `INSERT INTO actor_external_identities (actor_id, provider, subject) VALUES ($1, 'google', 'g-old')`, g)

	var out bytes.Buffer
	rep, err := Run(t.Context(), connect(t, idxCfg), nil, Options{Apply: true}, &out)
	if err != nil || !rep.Applied {
		t.Fatalf("apply at 020: %v\n%s", err, out.String())
	}
	if count(t, idxPool, `SELECT count(*) FROM actors`) != 1 ||
		count(t, idxPool, `SELECT count(*) FROM actor_profiles WHERE actor_id = $1`, g) != 1 ||
		count(t, idxPool, `SELECT count(*) FROM actors WHERE id = $1 AND password_hash = 'h'`, g) != 1 {
		t.Fatalf("merge at 020 must keep the google survivor with the profile and password\n%s", out.String())
	}
	err = goose.UpContext(t.Context(), idxSQL, identityxMigrations)
	if err != nil {
		t.Fatalf("021-027 after the merge: %v", err)
	}
}
