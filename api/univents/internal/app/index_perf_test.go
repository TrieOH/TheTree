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
	"github.com/jackc/pgx/v5/pgxpool"
)

//nolint:dupword // SQL VALUES/SELECT repeat uuidv7() across columns
const seedUniventsIndexSQL = `
	WITH ev AS (
		INSERT INTO events (id, owner_id, full_name, slug, status)
		SELECT uuidv7(), uuidv7(), 'Event ' || g, 'event-' || g, 'active'
		FROM generate_series(1, 20) g
		RETURNING id, owner_id
	),
	ed AS (
		INSERT INTO editions (id, event_id, edition_name, slug, is_draft, starts_at, ends_at, created_by)
		SELECT uuidv7(), ev.id, 'Edition ' || n, 'ed-' || n, false,
		       NOW() + (n * 10 || ' days')::interval,
		       NOW() + (n * 10 + 2 || ' days')::interval,
		       ev.owner_id
		FROM ev, generate_series(1, 5) n
		RETURNING id
	),
	tt AS (
		INSERT INTO ticket_types (id, edition_id, name, price)
		SELECT uuidv7(), ed.id, 'Ticket ' || n, 5000
		FROM ed, generate_series(1, 10) n
		RETURNING id, edition_id
	),
	pr AS (
		INSERT INTO products (id, edition_id, vendor_code)
		SELECT uuidv7(), ed.id, 'VC-' || n
		FROM ed, generate_series(1, 10) n
		RETURNING id, edition_id
	),
	pv AS (
		INSERT INTO product_variants (id, product_id, edition_id, vendor_code, name, price)
		SELECT uuidv7(), pr.id, pr.edition_id, 'V-' || pr.id || '-' || n, 'Var ' || n, 2500
		FROM pr, generate_series(1, 5) n
		RETURNING id, product_id, edition_id
	),
	pg AS (
		INSERT INTO programs (id, edition_id, name, kind)
		SELECT uuidv7(), ed.id, 'Program ' || n, 'activity'
		FROM ed, generate_series(1, 10) n
		RETURNING id, edition_id
	),
	po AS (
		INSERT INTO program_occurrences (id, program_id, edition_id, starts_at, ends_at)
		SELECT uuidv7(), pg.id, pg.edition_id, NOW(), NOW() + interval '1 hour'
		FROM pg, generate_series(1, 5) n
		RETURNING id, program_id, edition_id
	),
	reg AS (
		INSERT INTO registrations (id, edition_id, ticket_type_id, purchaser_id, attendee_user_id, attendee_email, attendee_name, status)
		SELECT uuidv7(), tt.edition_id, tt.id, uuidv7(), uuidv7(), 'u' || n || '-' || tt.id || '@test.dev', 'User ' || n, 'confirmed'
		FROM tt, generate_series(1, 10) n
		RETURNING id, edition_id
	),
	pp AS (
		INSERT INTO product_purchases (id, edition_id, variant_id, purchaser_id, quantity, status)
		SELECT uuidv7(), pv.edition_id, pv.id, uuidv7(), 1, 'confirmed'
		FROM pv, generate_series(1, 2) n
		RETURNING id
	)
	INSERT INTO badge_emissions (id, edition_id, user_id, origin, registration_id)
	SELECT uuidv7(), reg.edition_id, uuidv7(), 'participant', reg.id
	FROM reg;
`

func measureQueryWithPlan(t *testing.T, pool *pgxpool.Pool, name, query string, args ...any) string {
	t.Helper()
	ctx := context.Background()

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
	avg := sum / time.Duration(n)
	fmt.Printf("UNIVENTS %s | avg=%v | p50=%v | p95=%v | plan=%s\n", name, avg, durs[n/2], durs[n*95/100], plan)
	return plan
}

func TestMeasureUniventsIndexPerf(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real DB perf measurement in -short mode")
	}

	pool := testdb.Postgres(t, "../../db/migrations")
	ctx := context.Background()

	_, err := pool.Exec(ctx, seedUniventsIndexSQL)
	if err != nil {
		t.Fatalf("seed univents: %v", err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO program_participations (id, edition_id, occurrence_id, registration_id, status)
		SELECT uuidv7(), po.edition_id, po.id, r.id, 'registered'
		FROM (SELECT id, edition_id, row_number() OVER (PARTITION BY edition_id) rn FROM program_occurrences) po
		JOIN (SELECT id, edition_id, row_number() OVER (PARTITION BY edition_id) rn FROM registrations) r
		  ON r.edition_id = po.edition_id AND r.rn <= 20 AND po.rn <= 5;
	`)
	if err != nil {
		t.Fatalf("seed participations: %v", err)
	}
	_, err = pool.Exec(ctx, "ANALYZE;")
	if err != nil {
		t.Fatalf("ANALYZE: %v", err)
	}

	var targetEditionID, targetProductID, targetProgramID, targetRegID uuid.UUID
	err = pool.QueryRow(ctx, "SELECT id FROM editions LIMIT 1").Scan(&targetEditionID)
	if err != nil {
		t.Fatalf("pick edition: %v", err)
	}
	err = pool.QueryRow(ctx, "SELECT id FROM products WHERE edition_id = $1 LIMIT 1", targetEditionID).Scan(&targetProductID)
	if err != nil {
		t.Fatalf("pick product: %v", err)
	}
	err = pool.QueryRow(ctx, "SELECT id FROM programs WHERE edition_id = $1 LIMIT 1", targetEditionID).Scan(&targetProgramID)
	if err != nil {
		t.Fatalf("pick program: %v", err)
	}
	err = pool.QueryRow(ctx, "SELECT registration_id FROM program_participations LIMIT 1").Scan(&targetRegID)
	if err != nil {
		t.Fatalf("pick registration: %v", err)
	}

	checks := []struct {
		name  string
		query string
		arg   uuid.UUID
	}{
		{"list_ticket_types_by_edition", "SELECT id, name FROM ticket_types WHERE edition_id = $1 AND deleted_at IS NULL", targetEditionID},
		{"list_variants_by_product", "SELECT id, name FROM product_variants WHERE product_id = $1 AND deleted_at IS NULL", targetProductID},
		{"list_occurrences_by_program", "SELECT id FROM program_occurrences WHERE program_id = $1 AND deleted_at IS NULL", targetProgramID},
		{"list_product_purchases_by_edition", "SELECT id FROM product_purchases WHERE edition_id = $1 AND deleted_at IS NULL", targetEditionID},
		{"list_participations_by_registration", "SELECT id FROM program_participations WHERE registration_id = $1", targetRegID},
		{"list_badge_emissions_by_registration", "SELECT id FROM badge_emissions WHERE registration_id = $1", targetRegID},
	}
	for _, c := range checks {
		plan := measureQueryWithPlan(t, pool, c.name, c.query, c.arg)
		if strings.HasPrefix(plan, "Seq Scan") {
			t.Fatalf("%s fell back to sequential scan: %s", c.name, plan)
		}
	}
}
