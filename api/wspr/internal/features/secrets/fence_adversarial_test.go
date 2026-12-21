package secrets_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"wspr/internal/authctx"
	"wspr/internal/edge"
	"wspr/internal/features/keys"
	"wspr/internal/features/secrets"
	"wspr/internal/sqlc"
	"wspr/internal/wsprcrypto"
	"wspr/models"

	"github.com/TrieOH/ts/kit/database"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	testEdgeURL    = "http://127.0.0.1:8787"
	testEdgeSecret = "local_fake_edge_secret_for_spike2"
	testDSN        = "postgres://wspr:wspr_local_fake_pass@127.0.0.1:5436/wspr?sslmode=disable"
)

type delayedEdge struct {
	inner     *edge.HTTPClient
	pushDelay time.Duration
}

func (d *delayedEdge) Enabled() bool { return d.inner.Enabled() }
func (d *delayedEdge) Fence(ctx context.Context, items []edge.FenceItem) error {
	return d.inner.Fence(ctx, items)
}
func (d *delayedEdge) Push(ctx context.Context, items []edge.PushItem) error {
	if d.pushDelay > 0 {
		time.Sleep(d.pushDelay)
	}
	return d.inner.Push(ctx, items)
}

func adminCtx() context.Context {
	return authctx.WithCaller(context.Background(), authctx.Caller{
		Kind:          authctx.KindAdmin,
		AdminID:       uuid.New(),
		Email:         "test-admin@wspr.local",
		EmailVerified: true,
	})
}

func fetchEdgeBundle(t *testing.T, rawKey string) (status int, edgeHdr string, b models.EncryptedBundle) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, testEdgeURL+"/bundle", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-API-Key", rawKey)
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(raw, &b); err != nil {
			t.Fatalf("unmarshal bundle: %v (raw=%s)", err, string(raw))
		}
	}
	return resp.StatusCode, resp.Header.Get("X-WSPR-Edge"), b
}

func TestFenceAdversarial(t *testing.T) {
	if os.Getenv("RUN_FENCE_TESTS") != "1" {
		t.Skip("set RUN_FENCE_TESTS=1 with wspr-db, wspr-server, and local worker running")
	}

	ctx := adminCtx()
	pool, err := pgxpool.New(ctx, testDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	q := sqlc.New(pool)
	tx := database.NewPGXTxRunner(pool)
	rootHex := os.Getenv("WSPR_ROOT_KEY")
	rootKey, err := wsprcrypto.ParseRootKey(rootHex)
	if err != nil {
		t.Fatal(err)
	}

	projSlug := "adv-" + uuid.New().String()[:8]
	p, err := q.CreateProject(ctx, sqlc.CreateProjectParams{Slug: projSlug, Name: projSlug})
	if err != nil {
		t.Fatal(err)
	}
	env, err := q.CreateEnvironment(ctx, sqlc.CreateEnvironmentParams{ProjectID: p.ID, Slug: "prod", Name: "prod"})
	if err != nil {
		t.Fatal(err)
	}

	edgeClient := edge.New(testEdgeURL, testEdgeSecret)
	secOps := secrets.New(secrets.Deps{Q: q, Tx: tx, Edge: edgeClient, RootKey: rootKey})
	keyOps := keys.New(keys.Deps{Q: q, Tx: tx, Edge: edgeClient, RootKey: rootKey})

	// Seed initial secret v2 + create key.
	if _, err := secOps.SetSecret(ctx, projSlug, "prod", "TOKEN", models.SetSecretInput{Value: "v_initial"}); err != nil {
		t.Fatal(err)
	}
	ck, err := keyOps.CreateKey(ctx, projSlug, "prod", models.CreateKeyInput{Name: "k1"})
	if err != nil {
		t.Fatal(err)
	}
	_, bk, err := wsprcrypto.DeriveServiceKey(ck.RawKey)
	if err != nil {
		t.Fatal(err)
	}

	// Verify initial edge HIT.
	st, hdr, bInitial := fetchEdgeBundle(t, ck.RawKey)
	if st != 200 || hdr != "HIT" {
		t.Fatalf("expected 200 HIT, got %d %s", st, hdr)
	}
	plain, err := wsprcrypto.OpenBundle(bk, bInitial.KeyID, bInitial.Version, bInitial.Nonce, bInitial.Ciphertext)
	if err != nil || plain["TOKEN"] != "v_initial" {
		t.Fatalf("unexpected initial bundle: %v %v", plain, err)
	}
	t.Logf("baseline: version=%d edge=%s TOKEN=%s", bInitial.Version, hdr, plain["TOKEN"])

	// --- Q7: Crash after each step of a write ---
	t.Run("Q7_write_crash_points", func(t *testing.T) {
		// Crash after_lock (before fence): Postgres rolls back, D1 untouched (still HIT v_initial).
		secOps.FaultHook = func(step string) error {
			if step == "after_lock" {
				return errors.New("simulated crash after_lock")
			}
			return nil
		}
		if _, err := secOps.SetSecret(ctx, projSlug, "prod", "TOKEN", models.SetSecretInput{Value: "should_rollback_1"}); err == nil {
			t.Fatal("expected error")
		}
		st, hdr, b := fetchEdgeBundle(t, ck.RawKey)
		m, _ := wsprcrypto.OpenBundle(bk, b.KeyID, b.Version, b.Nonce, b.Ciphertext)
		if st != 200 || m["TOKEN"] != "v_initial" {
			t.Fatalf("after_lock crash broke state: %d %s %v", st, hdr, m)
		}
		t.Logf("after_lock crash: status=%d edge=%s version=%d TOKEN=%s", st, hdr, b.Version, m["TOKEN"])

		// Crash after_fence / before_commit (Q10!): D1 took fence at N+1, Postgres rolled back!
		secOps.FaultHook = func(step string) error {
			if step == "before_commit" {
				return errors.New("simulated crash before_commit")
			}
			return nil
		}
		if _, err := secOps.SetSecret(ctx, projSlug, "prod", "TOKEN", models.SetSecretInput{Value: "should_rollback_2"}); err == nil {
			t.Fatal("expected error")
		}
		// Read twice: BOTH must be FENCED-MISS (D1 refuses refill of v2 because fenced_version=3!), and serve v_initial from Go.
		st1, hdr1, b1 := fetchEdgeBundle(t, ck.RawKey)
		st2, hdr2, b2 := fetchEdgeBundle(t, ck.RawKey)
		m1, _ := wsprcrypto.OpenBundle(bk, b1.KeyID, b1.Version, b1.Nonce, b1.Ciphertext)
		t.Logf("Q10 before_commit rollback: read1=(%d %s v%d %s) read2=(%d %s v%d)", st1, hdr1, b1.Version, m1["TOKEN"], st2, hdr2, b2.Version)
		if hdr1 != "FENCED-MISS" || hdr2 != "FENCED-MISS" {
			t.Fatalf("expected FENCED-MISS on both reads until next write, got %s, %s", hdr1, hdr2)
		}

		// Crash after_commit (before step 4 push!): Postgres committed v3, D1 fenced at 3, push skipped!
		secOps.FaultHook = func(step string) error {
			if step == "after_commit" {
				return errors.New("simulated crash after_commit")
			}
			return nil
		}
		if _, err := secOps.SetSecret(ctx, projSlug, "prod", "TOKEN", models.SetSecretInput{Value: "v_after_commit"}); err != nil {
			t.Fatalf("after_commit returns nil (commit succeeded): %v", err)
		}
		// First read MUST be FENCED-MISS -> Go serves v_after_commit and refills D1!
		st3, hdr3, b3 := fetchEdgeBundle(t, ck.RawKey)
		m3, err := wsprcrypto.OpenBundle(bk, b3.KeyID, b3.Version, b3.Nonce, b3.Ciphertext)
		if err != nil || st3 != 200 || m3["TOKEN"] != "v_after_commit" || hdr3 != "FENCED-MISS" {
			t.Fatalf("after_commit read1 failed: %d %s v%d %v %v", st3, hdr3, b3.Version, m3, err)
		}
		// Second read MUST be HIT with v_after_commit (self-healed via Go refill)!
		st4, hdr4, b4 := fetchEdgeBundle(t, ck.RawKey)
		m4, _ := wsprcrypto.OpenBundle(bk, b4.KeyID, b4.Version, b4.Nonce, b4.Ciphertext)
		t.Logf("after_commit crash: read1=(%d %s v%d %s) read2=(%d %s v%d %s)", st3, hdr3, b3.Version, m3["TOKEN"], st4, hdr4, b4.Version, m4["TOKEN"])
		if hdr4 != "HIT" || m4["TOKEN"] != "v_after_commit" {
			t.Fatalf("expected HIT after refill, got %s %v", hdr4, m4)
		}
		secOps.FaultHook = nil
	})

	// --- Q7b: Crash after each step of revoke ---
	t.Run("Q7_revoke_crash_points", func(t *testing.T) {
		kr, err := keyOps.CreateKey(ctx, projSlug, "prod", models.CreateKeyInput{Name: "k_revoke_test"})
		if err != nil {
			t.Fatal(err)
		}
		// Crash after revoke_after_fence (before Postgres commit): D1 permanently revoked!
		keyOps.FaultHook = func(step string) error {
			if step == "revoke_after_fence" {
				return errors.New("simulated crash after revoke fence")
			}
			return nil
		}
		if _, err := keyOps.RevokeKey(ctx, projSlug, "prod", kr.ID); err == nil {
			t.Fatal("expected error")
		}
		st, hdr, _ := fetchEdgeBundle(t, kr.RawKey)
		t.Logf("revoke_after_fence crash: edge returned status=%d hdr=%s (fail-closed!)", st, hdr)
		if st != 401 || hdr != "REVOKED" {
			t.Fatalf("expected 401 REVOKED, got %d %s", st, hdr)
		}
		// Retry revoke cleanly aligns Postgres too.
		keyOps.FaultHook = nil
		if _, err := keyOps.RevokeKey(ctx, projSlug, "prod", kr.ID); err != nil {
			t.Fatal(err)
		}
	})

	// --- Q8: Concurrent writes, reads, and revokes with delayed pushes ---
	t.Run("Q8_concurrent_delayed_pushes", func(t *testing.T) {
		kRev, err := keyOps.CreateKey(ctx, projSlug, "prod", models.CreateKeyInput{Name: "k_concurrent_rev"})
		if err != nil {
			t.Fatal(err)
		}
		slowEdge := &delayedEdge{inner: edgeClient, pushDelay: 150 * time.Millisecond}
		slowSecOps := secrets.New(secrets.Deps{Q: q, Tx: tx, Edge: slowEdge, RootKey: rootKey})

		var wg sync.WaitGroup
		var maxSeen atomic.Int64
		var regression atomic.Bool

		// 4 concurrent writers with delayed pushes
		for w := range 4 {
			wg.Add(1)
			go func(id int) {
				defer wg.Done()
				for i := range 5 {
					_, err := slowSecOps.SetSecret(ctx, projSlug, "prod", "CONC", models.SetSecretInput{
						Value: fmt.Sprintf("w%d-i%d", id, i),
					})
					if err != nil {
						t.Errorf("writer %d-%d: %v", id, i, err)
					}
				}
			}(w)
		}

		// Continuous reader checking monotonicity
		stopRead := make(chan struct{})
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stopRead:
					return
				default:
					st, _, b := fetchEdgeBundle(t, ck.RawKey)
					if st == 200 {
						prev := maxSeen.Load()
						if b.Version < prev {
							regression.Store(true)
						}
						if b.Version > prev {
							maxSeen.Store(b.Version)
						}
					}
					time.Sleep(15 * time.Millisecond)
				}
			}
		}()

		// Revoke kRev mid-flight while delayed pushes are in flight!
		time.Sleep(80 * time.Millisecond)
		if _, err := keyOps.RevokeKey(ctx, projSlug, "prod", kRev.ID); err != nil {
			t.Fatal(err)
		}
		stRev, hdrRev, _ := fetchEdgeBundle(t, kRev.RawKey)
		if stRev != 401 {
			t.Fatalf("revoked key succeeded mid-flight: %d %s", stRev, hdrRev)
		}

		time.Sleep(300 * time.Millisecond)
		close(stopRead)
		wg.Wait()

		// After all delayed pushes finish, kRev MUST STILL be 401!
		stRevAfter, hdrRevAfter, _ := fetchEdgeBundle(t, kRev.RawKey)
		if stRevAfter != 401 {
			t.Fatalf("delayed push resurrected revoked key! status=%d hdr=%s", stRevAfter, hdrRevAfter)
		}
		if regression.Load() {
			t.Fatal("version regression detected during concurrent writes + delayed pushes!")
		}
		t.Logf("Q8 passed: maxVersion=%d, regression=false, revoked_after_delayed_pushes=%d (%s)", maxSeen.Load(), stRevAfter, hdrRevAfter)
	})

	// --- Q9: Multi-key write cost ---
	t.Run("Q9_multikey_write_cost", func(t *testing.T) {
		for i := range 10 {
			if _, err := keyOps.CreateKey(ctx, projSlug, "prod", models.CreateKeyInput{Name: fmt.Sprintf("bulk-%d", i)}); err != nil {
				t.Fatal(err)
			}
		}
		t0 := time.Now()
		if _, err := secOps.SetSecret(ctx, projSlug, "prod", "BULK_TEST", models.SetSecretInput{Value: "ok"}); err != nil {
			t.Fatal(err)
		}
		t.Logf("Q9: 11-key fenced write + bundle seal + batch push took %s", time.Since(t0))
	})

	// --- Q11 & Q12: Replay old bundle & tamper/read with D1 contents only ---
	t.Run("Q11_and_Q12_crypto_and_replay", func(t *testing.T) {
		// Q11: Replay bInitial (version 2) directly against client OpenBundle (simulating malicious D1 serving old row).
		replayed, err := wsprcrypto.OpenBundle(bk, bInitial.KeyID, bInitial.Version, bInitial.Nonce, bInitial.Ciphertext)
		if err != nil {
			t.Fatalf("expected replay of older valid bundle to decrypt: %v", err)
		}
		t.Logf("Q11 confirmed: replayed older bundle v%d decrypted cleanly -> TOKEN=%s (stateless client cannot detect D1 rollback)", bInitial.Version, replayed["TOKEN"])

		// Q12a: Tamper ciphertext byte -> GCM fails.
		ctBytes, _ := base64.StdEncoding.DecodeString(bInitial.Ciphertext)
		ctBytes[0] ^= 0xff
		if _, err := wsprcrypto.OpenBundle(bk, bInitial.KeyID, bInitial.Version, bInitial.Nonce, base64.StdEncoding.EncodeToString(ctBytes)); err == nil {
			t.Fatal("tampered ciphertext should fail GCM")
		}
		// Q12b: Tamper version (AAD) -> GCM fails.
		if _, err := wsprcrypto.OpenBundle(bk, bInitial.KeyID, bInitial.Version+99, bInitial.Nonce, bInitial.Ciphertext); err == nil {
			t.Fatal("tampered version AAD should fail GCM")
		}
		// Q12c: Try decrypting with wrong key (e.g. lookup_hash bytes as key) -> GCM fails.
		lh, _, _ := wsprcrypto.DeriveServiceKey(ck.RawKey)
		if _, err := wsprcrypto.OpenBundle([]byte(lh[:32]), bInitial.KeyID, bInitial.Version, bInitial.Nonce, bInitial.Ciphertext); err == nil {
			t.Fatal("wrong key should fail GCM")
		}
		t.Logf("Q12 confirmed: ciphertext tamper, AAD version tamper, and wrong-key decrypt all rejected by AES-256-GCM")
	})

	_ = env
}
