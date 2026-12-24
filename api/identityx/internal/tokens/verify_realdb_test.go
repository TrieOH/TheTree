package tokens_test

import (
	"context"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"IdentityX/internal/testseed"
	"IdentityX/internal/tokens"
	"IdentityX/models"
)

// newRealDBVerifyEnv is a Manager with its actor's pair, counting its queries.
func newRealDBVerifyEnv(tb testing.TB) (*tokens.Manager, *models.UserTokensOutput, *atomic.Int64) {
	tb.Helper()
	w := testseed.New(tb)
	w.SigningKey(nil)
	actor := w.Actor("perf@trieoh.com", testseed.WithHash("test-hash"))
	// Seed 2,000 realistic blacklist rows so Postgres exercises index scans.
	w.Exec(`INSERT INTO blacklist_entries (type, target, expires_at)
		SELECT 'token', gen_random_uuid()::text, NOW() + INTERVAL '24 hours' FROM generate_series(1, 2000)`)

	queries := &atomic.Int64{}
	w = w.Hook(func(string) error {
		queries.Add(1)
		return nil
	})
	mgr := tokens.NewManager(w.DB, tokens.Config{
		Issuer:     "https://identityx.test",
		AccessTTL:  15 * time.Minute,
		RefreshTTL: 24 * time.Hour,
		Vault:      testseed.Vault,
	}, tokens.WithTx(w.Tx))
	pair, err := mgr.Mint(context.Background(), actor)
	if err != nil {
		tb.Fatalf("mgr.Mint: %v", err)
	}
	return mgr, pair, queries
}

func TestMeasureVerifyRealDB(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real DB perf measurement in -short mode")
	}

	mgr, pair, counter := newRealDBVerifyEnv(t)
	ctx := context.Background()

	measure := func(name string, n int, fn func() error) {
		// Warmup (5 calls)
		for range 5 {
			err := fn()
			if err != nil {
				t.Fatalf("%s warmup: %v", name, err)
			}
		}

		counter.Store(0)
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
		queries := counter.Load()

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
	mgr, pair, _ := newRealDBVerifyEnv(b)
	ctx := context.Background()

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
