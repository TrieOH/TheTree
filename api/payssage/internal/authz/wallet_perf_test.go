package authz_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"payssage/internal/authz"
	"payssage/internal/features/orgs"
	"payssage/internal/features/wallets"
	"payssage/internal/sqlc"
	"payssage/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/testdb"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type queryCounter struct {
	count atomic.Int64
}

func (q *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	q.count.Add(1)
	return ctx
}

func (q *queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func seedPayssagePerfData(ctx context.Context, tb testing.TB, pool *pgxpool.Pool) uuid.UUID {
	tb.Helper()
	//nolint:dupword // SQL seed generates two UUIDs per row
	_, err := pool.Exec(ctx, `
		WITH ws AS (
			INSERT INTO wallets (id, owner_id, name)
			SELECT uuidv7(), uuidv7(), 'W-' || g
			FROM generate_series(1, 50) g
			RETURNING id, owner_id
		),
		sl AS (
			INSERT INTO sellers (id, wallet_id, provider, provider_user_id, credentials)
			SELECT uuidv7(), ws.id, 'mercado_pago', 'acct-' || ws.id, '{}'::jsonb
			FROM ws
			RETURNING id, wallet_id
		),
		it AS (
			INSERT INTO intents (id, wallet_id, seller_id, amount_cents, currency, status, provider)
			SELECT uuidv7(), sl.wallet_id, sl.id, 1000, 'BRL', 'succeeded', 'mercado_pago'
			FROM sl
			RETURNING id, wallet_id
		),
		ep AS (
			INSERT INTO webhook_endpoints (id, wallet_id, name, url, secret)
			SELECT uuidv7(), ws.id, 'ep', 'https://example.com/wh', 'sec'
			FROM ws
			RETURNING id, wallet_id
		),
		ev AS (
			INSERT INTO webhook_events (id, wallet_id, intent_id, provider, external_id, event_type, payload)
			SELECT uuidv7(), it.wallet_id, it.id, 'mercado_pago', 'ext-' || it.id || '-' || n, 'payment.succeeded', '{}'::jsonb
			FROM it, generate_series(1, 100) n
			RETURNING id, wallet_id
		),
		os AS (
			INSERT INTO oauth_states (state, wallet_id, owner_id, provider, flow, final_redirect_url, expires_at)
			SELECT 'st-' || ws.id || '-' || n, ws.id, ws.owner_id, 'mercado_pago', 'seller', 'https://app.test', NOW() + interval '1 hour'
			FROM ws, generate_series(1, 40) n
			RETURNING state
		)
		INSERT INTO webhook_deliveries (id, endpoint_id, event_id, status, attempts, created_at)
		SELECT uuidv7(), ep.id, ev.id,
		       CASE WHEN row_number() OVER () <= 50 THEN 'pending' ELSE 'delivered' END,
		       CASE WHEN row_number() OVER () <= 50 THEN 0 ELSE 1 END,
		       NOW() - interval '5 minutes'
		FROM ev JOIN ep ON ep.wallet_id = ev.wallet_id;
	`)
	if err != nil {
		tb.Fatalf("seed payssage: %v", err)
	}
	_, err = pool.Exec(ctx, "ANALYZE;")
	if err != nil {
		tb.Fatalf("ANALYZE: %v", err)
	}

	var targetWalletID uuid.UUID
	err = pool.QueryRow(ctx, "SELECT wallet_id FROM webhook_events LIMIT 1").Scan(&targetWalletID)
	if err != nil {
		tb.Fatalf("pick wallet: %v", err)
	}
	return targetWalletID
}

func benchExplainQuery(ctx context.Context, tb testing.TB, pool *pgxpool.Pool, name, query string, args ...any) string {
	tb.Helper()
	var plan string
	rows, err := pool.Query(ctx, "EXPLAIN "+query, args...)
	if err != nil {
		tb.Fatalf("%s explain: %v", name, err)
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
			tb.Fatalf("%s warmup: %v", name, err)
		}
		for r.Next() {
		}
		r.Close()
	}

	const n = 200
	qd := make([]time.Duration, n)
	for i := range n {
		t0 := time.Now()
		r, err := pool.Query(ctx, query, args...)
		if err != nil {
			tb.Fatalf("%s query: %v", name, err)
		}
		for r.Next() {
		}
		r.Close()
		qd[i] = time.Since(t0)
	}
	slices.Sort(qd)
	var sum time.Duration
	for _, d := range qd {
		sum += d
	}
	fmt.Printf("PAYSSAGE_IDX %s | avg=%v | p50=%v | p95=%v | plan=%s\n", name, sum/time.Duration(n), qd[n/2], qd[n*95/100], plan)
	return plan
}

func TestMeasurePayssageAuthzAndIndexes(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real DB perf measurement in -short mode")
	}

	basePool := testdb.Postgres(t, "../../db/migrations")
	counter := &queryCounter{}
	cfg := basePool.Config().Copy()
	cfg.ConnConfig.Tracer = counter
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("pgxpool.NewWithConfig: %v", err)
	}
	defer pool.Close()

	ctx := context.Background()
	q := sqlc.New(pool)
	orgsRepo := orgs.NewRepo(q)
	walletsRepo := wallets.NewRepo(q)
	svc := authz.New(orgsRepo, walletsRepo)

	ownerID := uuid.New()
	memberID := uuid.New()
	org, err := orgsRepo.Create(ctx, models.Organization{OwnerID: ownerID, Name: "Perf Org", Slug: "perf-org"})
	if err != nil {
		t.Fatalf("create org: %v", err)
	}
	err = orgsRepo.AddMember(ctx, models.OrganizationMember{OrganizationID: org.ID, MemberID: memberID, Role: models.OrganizationRoleAdmin})
	if err != nil {
		t.Fatalf("add org member: %v", err)
	}
	orgWallet, err := walletsRepo.Create(ctx, models.Wallet{OwnerID: ownerID, OrganizationID: &org.ID, Name: "Org Wallet"})
	if err != nil {
		t.Fatalf("create org wallet: %v", err)
	}

	memberCtx := idx.WithIdentity(ctx, &idx.Identity{Sub: idx.Subject{ID: memberID, Type: idx.HumanActorType}})
	for range 10 {
		_, err = svc.Wallet(memberCtx, orgWallet.ID, models.OrganizationRoleAdmin)
		if err != nil {
			t.Fatalf("warmup Authz.Wallet: %v", err)
		}
	}

	const authN = 500
	counter.count.Store(0)
	durs := make([]time.Duration, authN)
	startAll := time.Now()
	for i := range authN {
		t0 := time.Now()
		_, err = svc.Wallet(memberCtx, orgWallet.ID, models.OrganizationRoleAdmin)
		if err != nil {
			t.Fatalf("Authz.Wallet iter %d: %v", i, err)
		}
		durs[i] = time.Since(t0)
	}
	total := time.Since(startAll)
	queries := counter.count.Load()
	slices.Sort(durs)
	fmt.Printf("PAYSSAGE_AUTHZ_WALLET | n=%d | queries/call=%.2f | avg=%v | p50=%v | p95=%v | ops/s=%.1f\n",
		authN, float64(queries)/float64(authN), total/time.Duration(authN), durs[authN/2], durs[authN*95/100], float64(authN)/total.Seconds())
	if queries != authN {
		t.Fatalf("Authz.Wallet executed %d queries for %d calls, want %d (1/call)", queries, authN, authN)
	}

	targetWalletID := seedPayssagePerfData(ctx, t, pool)
	p1 := benchExplainQuery(ctx, t, pool, "webhook_events_by_wallet", "SELECT id FROM webhook_events WHERE wallet_id = $1", targetWalletID)
	p2 := benchExplainQuery(ctx, t, pool, "oauth_states_by_wallet", "SELECT state FROM oauth_states WHERE wallet_id = $1", targetWalletID)
	benchExplainQuery(ctx, t, pool, "list_unsent_deliveries", "SELECT id FROM webhook_deliveries WHERE status = 'pending' AND attempts = 0 AND created_at < NOW() ORDER BY created_at LIMIT 50")

	if strings.Contains(p1, "Seq Scan") {
		t.Fatalf("webhook_events_by_wallet unexpectedly used Seq Scan: %s", p1)
	}
	if strings.Contains(p2, "Seq Scan") {
		t.Fatalf("oauth_states_by_wallet unexpectedly used Seq Scan: %s", p2)
	}
}
