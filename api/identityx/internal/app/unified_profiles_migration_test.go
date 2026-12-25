package app_test

import (
	"database/sql"
	"errors"
	"strings"
	"testing"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/problems"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

type v20Seed struct {
	platOwnerID  uuid.UUID
	platActor2ID uuid.UUID
	projActor1ID uuid.UUID
	projActor2ID uuid.UUID
	projActor3ID uuid.UUID
	org1ID       uuid.UUID
	org2ID       uuid.UUID
	profileCount int
}

func mustQueryUUID(t *testing.T, pool *pgxpool.Pool, query string, args ...any) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(t.Context(), query, args...).Scan(&id)
	if err != nil {
		t.Fatalf("query uuid (%s): %v", query, err)
	}
	return id
}

func seedV20ProfilesData(t *testing.T, pool *pgxpool.Pool) v20Seed {
	t.Helper()
	var s v20Seed
	s.platOwnerID = mustQueryUUID(t, pool,
		`INSERT INTO actors (auth_method, password_hash, email, type) VALUES ('password', 'h', 'owner@test.dev', 'human') RETURNING id`)
	s.platActor2ID = mustQueryUUID(t, pool,
		`INSERT INTO actors (auth_method, password_hash, email, type) VALUES ('password', 'h', 'second@test.dev', 'human') RETURNING id`)
	s.org1ID = mustQueryUUID(t, pool,
		`INSERT INTO organizations (owner_id, name, slug) VALUES ($1, 'Café Org', 'Café Org!') RETURNING id`, s.platOwnerID)
	s.org2ID = mustQueryUUID(t, pool,
		`INSERT INTO organizations (owner_id, name, slug) VALUES ($1, 'Jose Silva Org', 'José Silva') RETURNING id`, s.platOwnerID)

	projID := mustQueryUUID(t, pool,
		`INSERT INTO projects (organization_id, owner_id, name, brand_slug) VALUES ($1, $2, 'Proj', 'myproj') RETURNING id`, s.org1ID, s.platOwnerID)
	s.projActor1ID = mustQueryUUID(t, pool,
		`INSERT INTO actors (project_id, auth_method, password_hash, email, type) VALUES ($1, 'password', 'h', 'a1@test.dev', 'human') RETURNING id`, projID)
	s.projActor2ID = mustQueryUUID(t, pool,
		`INSERT INTO actors (project_id, auth_method, password_hash, email, type) VALUES ($1, 'password', 'h', 'a2@test.dev', 'human') RETURNING id`, projID)
	s.projActor3ID = mustQueryUUID(t, pool,
		`INSERT INTO actors (project_id, auth_method, password_hash, email, type) VALUES ($1, 'password', 'h', 'a3@test.dev', 'human') RETURNING id`, projID)

	seedProfiles := []struct {
		actorID uuid.UUID
		handle  string
		ts      string
	}{
		// Email handle -> local part "alice.smith" -> "alice-smith"
		{s.platOwnerID, "Alice.Smith@Example.COM", "2026-01-01T00:00:00Z"},
		// Accented + spaces -> "jose-silva" (wins rank 1 over projActor1 and org2)
		{s.platActor2ID, "José  Silva", "2026-01-02T00:00:00Z"},
		// Collides with platActor2 after normalization -> "jose-silva-2"
		{s.projActor1ID, "Jose Silva!", "2026-01-03T00:00:00Z"},
		// Too short after stripping -> fallback u_<6 hex>
		{s.projActor2ID, "@@@!", "2026-01-04T00:00:00Z"},
		// Leading/trailing punctuation + >39 chars
		{s.projActor3ID, "---abcdefghijklmnopqrstuvwxyz0123456789extra---", "2026-01-05T00:00:00Z"},
	}
	for _, sp := range seedProfiles {
		_, err := pool.Exec(t.Context(),
			`INSERT INTO actor_profiles (actor_id, handle, updated_at) VALUES ($1, $2, $3::timestamptz)`,
			sp.actorID, sp.handle, sp.ts)
		if err != nil {
			t.Fatalf("seed actor_profile %s: %v", sp.handle, err)
		}
	}
	s.profileCount = len(seedProfiles)
	return s
}

func assertMigratedProfile(t *testing.T, pool *pgxpool.Pool, col string, ownerID uuid.UUID, wantHandle, wantVis string) {
	t.Helper()
	var gotHandle, gotVis string
	err := pool.QueryRow(t.Context(), "SELECT handle, visibility FROM profiles WHERE "+col+" = $1", ownerID).Scan(&gotHandle, &gotVis)
	if err != nil {
		t.Fatalf("query profile %s=%s: %v", col, ownerID, err)
	}
	if wantHandle != "" && gotHandle != wantHandle {
		t.Errorf("%s=%s handle = %q, want %q", col, ownerID, gotHandle, wantHandle)
	}
	if gotVis != wantVis {
		t.Errorf("%s=%s visibility = %q, want %q", col, ownerID, gotVis, wantVis)
	}
}

func assertHandleEdgeCases(t *testing.T, pool *pgxpool.Pool, s v20Seed) {
	t.Helper()
	var fallbackHandle, clampedHandle string
	err := pool.QueryRow(t.Context(), "SELECT handle FROM profiles WHERE actor_id = $1", s.projActor2ID).Scan(&fallbackHandle)
	if err != nil {
		t.Fatalf("query fallback handle: %v", err)
	}
	if len(fallbackHandle) != 8 || fallbackHandle[:2] != "u_" {
		t.Errorf("fallback handle = %q, want u_<6 hex>", fallbackHandle)
	}
	err = pool.QueryRow(t.Context(), "SELECT handle FROM profiles WHERE actor_id = $1", s.projActor3ID).Scan(&clampedHandle)
	if err != nil {
		t.Fatalf("query clamped handle: %v", err)
	}
	if len(clampedHandle) != 39 {
		t.Errorf("clamped handle len = %d (%q), want 39", len(clampedHandle), clampedHandle)
	}
}

func assertMigrationDownRestoresV20(t *testing.T, pool *pgxpool.Pool, sqlDB *sql.DB, s v20Seed) {
	t.Helper()
	err := goose.DownToContext(t.Context(), sqlDB, "../../db/migrations", 20)
	if err != nil {
		t.Fatalf("goose down to 20 (second time): %v", err)
	}
	var restoredSlug string
	err = pool.QueryRow(t.Context(), "SELECT slug FROM organizations WHERE id = $1", s.org1ID).Scan(&restoredSlug)
	if err != nil {
		t.Fatalf("read restored organizations.slug: %v", err)
	}
	if restoredSlug != "cafe-org" {
		t.Errorf("restored slug = %q, want cafe-org", restoredSlug)
	}
	var actorProfileCount int
	err = pool.QueryRow(t.Context(), "SELECT count(*) FROM actor_profiles").Scan(&actorProfileCount)
	if err != nil {
		t.Fatalf("count actor_profiles: %v", err)
	}
	if actorProfileCount != s.profileCount {
		t.Errorf("actor_profiles count = %d, want %d", actorProfileCount, s.profileCount)
	}
}

func assertHandleCollisionErrors(t *testing.T, pool *pgxpool.Pool, ownerID uuid.UUID) {
	t.Helper()
	ctx := t.Context()
	db := sqlc.NewDB(pool)

	// Creating an org with a handle already owned by an actor returns ErrOrgSlugTaken.
	_, err := db.CreateOrganization(ctx, sqlc.CreateOrganizationParams{
		OwnerID: &ownerID,
		Name:    "Collision Org",
		Slug:    "alice-smith", Visibility: models.ProfileVisibilityPrivate})
	if !errors.Is(err, errs.ErrOrgSlugTaken) {
		t.Fatalf("org create with taken actor handle: got %v, want ErrOrgSlugTaken", err)
	}

	// Upserting an actor profile with a handle already owned by an org returns ErrHandleTaken.
	takenOrgHandle := new("cafe-org")
	_, err = db.UpsertActorProfile(ctx, sqlc.UpsertActorProfileParams{
		ActorID:       &ownerID,
		Handle:        takenOrgHandle,
		Visibility:    new(string(models.ProfileVisibilityPrivate)),
		Profile:       []byte(`{}`),
		SchemaVersion: 1})
	if !errors.Is(err, errs.ErrHandleTaken) {
		t.Fatalf("actor profile upsert with taken org handle: got %v, want ErrHandleTaken", err)
	}
}

// openIsolatedDB creates a throwaway database on the testdb Postgres instance
// so migration up/down tests do not touch the shared schema or goose_db_version.
func openIsolatedDB(t *testing.T, adminPool *pgxpool.Pool) (*pgxpool.Pool, *sql.DB) {
	t.Helper()
	ctx := t.Context()
	dbName := "mig021_" + strings.ReplaceAll(uuid.New().String(), "-", "")[:12]

	_, err := adminPool.Exec(ctx, "CREATE DATABASE "+dbName)
	if err != nil {
		t.Fatalf("create temp db %s: %v", dbName, err)
	}

	cfg := adminPool.Config().Copy()
	cfg.ConnConfig.Database = dbName
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		_, _ = adminPool.Exec(ctx, "DROP DATABASE IF EXISTS "+dbName+" WITH (FORCE)")
		t.Fatalf("connect temp db %s: %v", dbName, err)
	}
	sqlDB := stdlib.OpenDBFromPool(pool)

	t.Cleanup(func() {
		_ = sqlDB.Close()
		pool.Close()
		_, _ = adminPool.Exec(t.Context(), "DROP DATABASE IF EXISTS "+dbName+" WITH (FORCE)")
	})
	return pool, sqlDB
}

// TestUnifiedProfilesMigrationUpDownAndNormalization exercises migration 021
// against a real Postgres: migrates up to 020, seeds actors (platform + project)
// and organizations with accented, email, spaced, too-short, and colliding
// handles/slugs, runs 021 up, asserts normalization/deduplication/visibility,
// rolls back to 020 to verify down restores organizations.slug and
// actor_profiles, then migrates back up to 021 and exercises org/profile
// handle collisions.
func TestUnifiedProfilesMigrationUpDownAndNormalization(t *testing.T) {
	adminPool := testdb.Postgres(t, "../../db/migrations")
	pool, sqlDB := openIsolatedDB(t, adminPool)
	ctx := t.Context()
	database.UseConstraints(problems.Constraints())

	err := goose.SetDialect("postgres")
	if err != nil {
		t.Fatalf("goose dialect: %v", err)
	}
	err = goose.UpToContext(ctx, sqlDB, "../../db/migrations", 20)
	if err != nil {
		t.Fatalf("goose up to 20: %v", err)
	}

	s := seedV20ProfilesData(t, pool)

	err = goose.UpContext(ctx, sqlDB, "../../db/migrations")
	if err != nil {
		t.Fatalf("goose up to 21: %v", err)
	}

	assertMigratedProfile(t, pool, "actor_id", s.platOwnerID, "alice-smith", "private")
	assertMigratedProfile(t, pool, "actor_id", s.platActor2ID, "jose-silva", "private")
	assertMigratedProfile(t, pool, "actor_id", s.projActor1ID, "jose-silva-2", "public")
	assertMigratedProfile(t, pool, "organization_id", s.org1ID, "cafe-org", "private")
	assertMigratedProfile(t, pool, "organization_id", s.org2ID, "jose-silva-3", "private")

	assertHandleEdgeCases(t, pool, s)
	assertMigrationDownRestoresV20(t, pool, sqlDB, s)

	err = goose.UpContext(ctx, sqlDB, "../../db/migrations")
	if err != nil {
		t.Fatalf("goose up to 21 (second time): %v", err)
	}
	assertHandleCollisionErrors(t, pool, s.platOwnerID)
}
