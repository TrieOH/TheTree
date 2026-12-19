package app_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/testdb"
)

const seedIdentityXIndexSQL = `
	WITH owners AS (
		INSERT INTO actors (id, auth_method, password_hash, email, type)
		SELECT uuidv7(), 'password', 'hash', 'owner-' || g || '@test.dev', 'human'
		FROM generate_series(1, 200) g
		RETURNING id
	),
	orgs AS (
		INSERT INTO organizations (id, owner_id, name)
		SELECT uuidv7(), o.id, 'Org ' || n
		FROM owners o, generate_series(1, 10) n
		RETURNING id, owner_id
	),
	org_profiles AS (
		INSERT INTO profiles (organization_id, handle, visibility, profile)
		SELECT id, 'o-' || substr(md5(id::text), 1, 12), 'private', '{}'::jsonb
		FROM orgs
	),
	projs AS (
		INSERT INTO projects (id, organization_id, owner_id, name, brand_slug)
		SELECT uuidv7(), orgs.id, orgs.owner_id, 'Proj ' || n, 'p' || translate(substr(md5(orgs.id::text || n::text), 1, 8), '0123456789', 'ghijklmnop')
		FROM orgs, generate_series(1, 1) n
		RETURNING id
	),
	pactors AS (
		INSERT INTO actors (id, project_id, auth_method, password_hash, email, type)
		SELECT uuidv7(), p.id, 'password', 'hash', 'u' || n || '-' || p.id || '@test.dev', 'human'
		FROM (SELECT id FROM projs LIMIT 100) p, generate_series(1, 100) n
		RETURNING id
	)
	INSERT INTO profiles (actor_id, handle, visibility, profile)
	SELECT id, 'h-' || substr(md5(id::text), 1, 12), 'public', '{}'::jsonb
	FROM pactors;
`

func TestMeasureIdentityXIndexPerf(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real DB perf measurement in -short mode")
	}

	pool := testdb.Postgres(t, "../../db/migrations")
	ctx := context.Background()

	_, err := pool.Exec(ctx, seedIdentityXIndexSQL)
	if err != nil {
		t.Fatalf("seed identityx: %v", err)
	}
	_, err = pool.Exec(ctx, "ANALYZE;")
	if err != nil {
		t.Fatalf("ANALYZE: %v", err)
	}

	var targetProjectID, targetOwnerID uuid.UUID
	err = pool.QueryRow(ctx, "SELECT project_id FROM actors WHERE project_id IS NOT NULL LIMIT 1").Scan(&targetProjectID)
	if err != nil {
		t.Fatalf("pick project: %v", err)
	}
	err = pool.QueryRow(ctx, "SELECT owner_id FROM organizations LIMIT 1").Scan(&targetOwnerID)
	if err != nil {
		t.Fatalf("pick owner: %v", err)
	}

	benchQuery := func(name, query string, args ...any) {
		var plan string
		rows, err := pool.Query(ctx, "EXPLAIN "+query, args...)
		if err != nil {
			t.Fatalf("%s explain: %v", name, err)
		}
		for rows.Next() {
			var line string
			_ = rows.Scan(&line)
			if plan == "" {
				plan = line
			}
		}
		rows.Close()

		for range 10 {
			r, err := pool.Query(ctx, query, args...)
			if err != nil {
				t.Fatalf("%s warmup: %v", name, err)
			}
			for r.Next() {
			}
			r.Close()
		}

		const n = 200
		durs := make([]time.Duration, n)
		for i := range n {
			t0 := time.Now()
			r, err := pool.Query(ctx, query, args...)
			if err != nil {
				t.Fatalf("%s query: %v", name, err)
			}
			for r.Next() {
			}
			r.Close()
			durs[i] = time.Since(t0)
		}
		slices.Sort(durs)
		var sum time.Duration
		for _, d := range durs {
			sum += d
		}
		fmt.Printf("IDENTITYX_IDX %s | avg=%v | p50=%v | p95=%v | plan=%s\n", name, sum/time.Duration(n), durs[n/2], durs[n*95/100], plan)
		if strings.HasPrefix(plan, "Seq Scan") {
			t.Fatalf("%s fell back to sequential scan: %s", name, plan)
		}
	}

	benchQuery("list_actors_by_project", "SELECT id, email FROM actors WHERE project_id = $1", targetProjectID)
	benchQuery("list_orgs_by_owner", "SELECT id, name FROM organizations WHERE owner_id = $1", targetOwnerID)
	benchQuery("list_projects_by_owner", "SELECT id, name FROM projects WHERE owner_id = $1", targetOwnerID)
	benchQuery("list_profiles_by_project", "SELECT p.actor_id, p.handle FROM profiles p JOIN actors a ON a.id = p.actor_id WHERE a.project_id = $1", targetProjectID)
}
