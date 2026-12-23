package tokens_test

import (
	"context"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"IdentityX/internal/features/actors"
	"IdentityX/internal/features/blacklist"
	"IdentityX/internal/features/crypto_keys"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/keys"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/tokens"
	"IdentityX/models"
	"lib/crypto"

	"github.com/TrieOH/ts/kit/database"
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

func newRealDBVerifyEnv(t *testing.T) (*tokens.Manager, *models.UserTokensOutput, *models.Actor, *keys.Manager, *queryCounter) {
	t.Helper()
	basePool := testdb.Postgres(t, "../../db/migrations")

	counter := &queryCounter{}
	cfg := basePool.Config().Copy()
	cfg.ConnConfig.Tracer = counter
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("pgxpool.NewWithConfig: %v", err)
	}
	t.Cleanup(pool.Close)

	ctx := context.Background()
	q := sqlc.New(pool)
	tx := database.NewPGXTxRunner(pool)

	actorsRepo := actors.NewRepo(q)
	blRepo := blacklist.NewRepo(q)
	ckRepo := crypto_keys.NewRepo(q)
	projRepo := projects.NewRepo(q)

	vault, err := crypto.NewVault("31f3fea97f08089785ae4cde728114778347acbcd593e469e26a516cc5d723ec")
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}

	keysMgr := keys.NewManager(ckRepo, projRepo, keys.Config{
		KeyLifetime:    168 * time.Hour,
		RefreshTTL:     24 * time.Hour,
		RotateInterval: 24 * time.Hour,
		Vault:          vault,
	}, keys.WithTx(tx))

	err = keysMgr.Ensure(ctx, nil)
	if err != nil {
		t.Fatalf("keysMgr.Ensure: %v", err)
	}

	email := new("perf@trieoh.com")
	actor, err := actorsRepo.Register(ctx, models.Actor{
		Email:        email,
		AuthMethod:   models.PasswordAuthMethod,
		PasswordHash: new("test-hash"),
		Type:         models.HumanActorType,
	})
	if err != nil {
		t.Fatalf("actorsRepo.Register: %v", err)
	}

	// Seed 2,000 realistic blacklist rows so Postgres exercises index scans.
	expires := new(time.Now().Add(24 * time.Hour))
	for range 2000 {
		_, err := blRepo.Append(ctx, models.BlacklistEntry{
			Type:      models.BlacklistEntryTypeToken,
			Target:    uuid.New().String(),
			ExpiresAt: expires,
		})
		if err != nil {
			t.Fatalf("seed blacklist: %v", err)
		}
	}

	mgr := tokens.NewManager(ckRepo, blRepo, actorsRepo, projRepo, tokens.Config{
		Issuer:     "https://identityx.test",
		AccessTTL:  15 * time.Minute,
		RefreshTTL: 24 * time.Hour,
		Vault:      vault,
	}, tokens.WithTx(tx), tokens.WithKeys(keysMgr))

	pair, err := mgr.Mint(ctx, actor)
	if err != nil {
		t.Fatalf("mgr.Mint: %v", err)
	}

	return mgr, pair, actor, keysMgr, counter
}

func TestMeasureVerifyRealDB(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real DB perf measurement in -short mode")
	}

	mgr, pair, _, _, counter := newRealDBVerifyEnv(t)
	ctx := context.Background()

	measure := func(name string, n int, fn func() error) {
		// Warmup (5 calls)
		for range 5 {
			err := fn()
			if err != nil {
				t.Fatalf("%s warmup: %v", name, err)
			}
		}

		counter.count.Store(0)
		durs := make([]time.Duration, n)
		startAll := time.Now()
		for i := range n {
			t0 := time.Now()
			err := fn()
			if err != nil {
				t.Fatalf("%s iter %d: %v", name, i, err)
			}
			durs[i] = time.Since(t0)
		}
		total := time.Since(startAll)
		queries := counter.count.Load()

		slices.Sort(durs)
		p50 := durs[n*50/100]
		p95 := durs[n*95/100]
		p99 := durs[n*99/100]
		avg := total / time.Duration(n)
		opsPerSec := float64(n) / total.Seconds()
		qPerCall := float64(queries) / float64(n)

		fmt.Printf("PERF %s | n=%d | queries/call=%.2f | avg=%v | p50=%v | p95=%v | p99=%v | ops/s=%.1f\n",
			name, n, qPerCall, avg, p50, p95, p99, opsPerSec)
		if queries != int64(n) {
			t.Fatalf("%s: expected 1 SQL query per Verify call (%d total), got %d", name, n, queries)
		}
	}

	const iters = 1000
	measure("access_verify", iters, func() error {
		return mgr.Verify(ctx, pair.AccessToken, &models.AccessClaims{})
	})
	measure("refresh_verify", iters, func() error {
		return mgr.Verify(ctx, pair.RefreshToken, &models.RefreshClaims{})
	})

	// Verify revocation semantics against real Postgres with the merged query.
	err := mgr.Revoke(ctx, pair.AccessToken)
	if err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	err = mgr.Verify(ctx, pair.AccessToken, &models.AccessClaims{})
	if err == nil {
		t.Fatalf("expected revoked access token to fail")
	}
	err = mgr.Verify(ctx, pair.RefreshToken, &models.RefreshClaims{})
	if err == nil {
		t.Fatalf("expected refresh token anchored to revoked access token to fail")
	}
}

func BenchmarkVerifyRealDB(b *testing.B) {
	basePool := testdb.Postgres(b, "../../db/migrations")
	ctx := context.Background()
	q := sqlc.New(basePool)
	tx := database.NewPGXTxRunner(basePool)

	actorsRepo := actors.NewRepo(q)
	blRepo := blacklist.NewRepo(q)
	ckRepo := crypto_keys.NewRepo(q)
	projRepo := projects.NewRepo(q)

	vault, err := crypto.NewVault("31f3fea97f08089785ae4cde728114778347acbcd593e469e26a516cc5d723ec")
	if err != nil {
		b.Fatalf("NewVault: %v", err)
	}
	keysMgr := keys.NewManager(ckRepo, projRepo, keys.Config{
		KeyLifetime:    168 * time.Hour,
		RefreshTTL:     24 * time.Hour,
		RotateInterval: 24 * time.Hour,
		Vault:          vault,
	}, keys.WithTx(tx))
	err = keysMgr.Ensure(ctx, nil)
	if err != nil {
		b.Fatalf("Ensure: %v", err)
	}
	email := new("bench@trieoh.com")
	actor, err := actorsRepo.Register(ctx, models.Actor{Email: email, AuthMethod: models.PasswordAuthMethod, PasswordHash: new("test-hash"), Type: models.HumanActorType})
	if err != nil {
		b.Fatalf("Register: %v", err)
	}
	mgr := tokens.NewManager(ckRepo, blRepo, actorsRepo, projRepo, tokens.Config{
		Issuer: "https://identityx.test", AccessTTL: 15 * time.Minute, RefreshTTL: 24 * time.Hour, Vault: vault,
	}, tokens.WithTx(tx), tokens.WithKeys(keysMgr))
	pair, err := mgr.Mint(ctx, actor)
	if err != nil {
		b.Fatalf("Mint: %v", err)
	}

	b.Run("Access", func(b *testing.B) {
		// Warmup
		_ = mgr.Verify(ctx, pair.AccessToken, &models.AccessClaims{})
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			err := mgr.Verify(ctx, pair.AccessToken, &models.AccessClaims{})
			if err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Refresh", func(b *testing.B) {
		_ = mgr.Verify(ctx, pair.RefreshToken, &models.RefreshClaims{})
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			err := mgr.Verify(ctx, pair.RefreshToken, &models.RefreshClaims{})
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}
