package app_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/testdb"
)

func TestMeasureInformdIndexPerf(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real DB perf measurement in -short mode")
	}

	pool := testdb.Postgres(t, "../../db/migrations")
	ctx := context.Background()

	// Seed realistic multi-tenant volume (100 forms, 500 steps, 2,500 fields, 5,000 responses, 25,000 answers).
	//nolint:dupword // SQL SELECT repeats expressions across columns
	_, err := pool.Exec(ctx, `
		WITH ns AS (
			INSERT INTO namespaces (id, owner_id, name)
			SELECT uuidv7(), uuidv7(), 'ns-' || g
			FROM generate_series(1, 20) g
			RETURNING id, owner_id
		),
		nm AS (
			INSERT INTO namespace_members (user_id, namespace_id, role, added_by)
			SELECT uuidv7(), ns.id, 'member', ns.owner_id
			FROM ns, generate_series(1, 25) n
			RETURNING namespace_id
		),
		fm AS (
			INSERT INTO forms (id, owner_id, created_by, namespace_id, name, status, opened_at)
			SELECT uuidv7(), ns.owner_id, ns.owner_id, ns.id, 'form-' || n, 'open', NOW()
			FROM ns, generate_series(1, 5) n
			RETURNING id, owner_id
		),
		fmem AS (
			INSERT INTO form_members (form_id, user_id, role, added_by)
			SELECT fm.id, uuidv7(), 'member', fm.owner_id
			FROM fm, generate_series(1, 10) n
			RETURNING form_id
		),
		st AS (
			INSERT INTO steps (id, form_id, title, position_hint)
			SELECT uuidv7(), fm.id, 'Step ' || n, n
			FROM fm, generate_series(1, 5) n
			RETURNING id, form_id
		),
		fl AS (
			INSERT INTO fields (id, step_id, key, title, position_hint, type)
			SELECT uuidv7(), st.id, 'field_' || n, 'Field ' || n, n, 'string'
			FROM st, generate_series(1, 5) n
			RETURNING id, step_id
		),
		rp AS (
			INSERT INTO responses (id, form_id, email)
			SELECT uuidv7(), fm.id, 'r' || n || '@test.dev'
			FROM fm, generate_series(1, 50) n
			RETURNING id, form_id
		)
		SELECT 1;
	`)
	if err != nil {
		t.Fatalf("seed informd 1: %v", err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO answers (id, response_id, field_id, answer)
		SELECT uuidv7(), rp.id, f.id, '{"value":"ok"}'::jsonb
		FROM responses rp
		JOIN (
			SELECT fl.id, st.form_id, row_number() OVER (PARTITION BY st.form_id) rn
			FROM fields fl JOIN steps st ON st.id = fl.step_id
		) f ON f.form_id = rp.form_id AND f.rn <= 5;
	`)
	if err != nil {
		t.Fatalf("seed informd answers: %v", err)
	}
	_, err = pool.Exec(ctx, "ANALYZE;")
	if err != nil {
		t.Fatalf("ANALYZE: %v", err)
	}

	var targetFormID, targetNamespaceID, targetFieldID uuid.UUID
	err = pool.QueryRow(ctx, "SELECT id, namespace_id FROM forms LIMIT 1").Scan(&targetFormID, &targetNamespaceID)
	if err != nil {
		t.Fatalf("pick form: %v", err)
	}
	err = pool.QueryRow(ctx, "SELECT fl.id FROM fields fl JOIN steps st ON st.id = fl.step_id WHERE st.form_id = $1 LIMIT 1", targetFormID).Scan(&targetFieldID)
	if err != nil {
		t.Fatalf("pick field: %v", err)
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
		avg := sum / time.Duration(n)
		fmt.Printf("INFORMD %s | avg=%v | p50=%v | p95=%v | plan=%s\n", name, avg, durs[n/2], durs[n*95/100], plan)
	}

	benchQuery("list_steps_by_form", "SELECT id, title FROM steps WHERE form_id = $1 ORDER BY position_hint", targetFormID)
	benchQuery("list_fields_by_form", "SELECT f.id, f.title FROM fields f INNER JOIN steps s ON f.step_id = s.id WHERE s.form_id = $1", targetFormID)
	benchQuery("list_responses_by_form", "SELECT id, email FROM responses WHERE form_id = $1", targetFormID)
	benchQuery("list_answers_by_form", "SELECT a.id FROM answers a INNER JOIN responses r ON a.response_id = r.id WHERE r.form_id = $1", targetFormID)
	benchQuery("list_answers_by_field", "SELECT id FROM answers WHERE field_id = $1", targetFieldID)
	benchQuery("list_form_members", "SELECT user_id, role FROM form_members WHERE form_id = $1", targetFormID)
	benchQuery("list_namespace_members", "SELECT user_id, role FROM namespace_members WHERE namespace_id = $1", targetNamespaceID)
}
