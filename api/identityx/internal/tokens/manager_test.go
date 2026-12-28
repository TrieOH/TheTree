package tokens

import (
	"context"
	"errors"
	"testing"
	"time"

	"IdentityX/gen/errs"
	"IdentityX/internal/testseed"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/testdb"
)

const (
	testIssuer     = "test-issuer"
	testAccessTTL  = 15 * time.Minute
	testRefreshTTL = 24 * time.Hour
)

// fixture is a Manager over a database with an actor and a real signing key,
// so tests mint, rotate, and revoke real signed tokens through the seam. The
// Manager and the database agree on what time it is: move it with tick.
type fixture struct {
	*testseed.World

	t     *testing.T
	mgr   *Manager
	key   *models.CryptoKey
	actor *models.Actor
	now   time.Time
	clock *testdb.Clock
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second).Add(300 * time.Millisecond)
	w, clock := testseed.At(t, now)
	f := &fixture{World: w, t: t, now: now, clock: clock, key: w.SigningKey(nil), actor: w.Actor("actor@trieoh.com")}
	f.mgr = NewManager(w.DB, Config{
		Issuer:     testIssuer,
		AccessTTL:  testAccessTTL,
		RefreshTTL: testRefreshTTL,
		Vault:      testseed.Vault,
	}, WithClock(func() time.Time { return f.now }))
	return f
}

func (f *fixture) tick(d time.Duration) {
	f.t.Helper()
	f.now = f.now.Add(d)
	f.clock.Set(f.now)
}

// mint signs a fresh pair through the Manager's own Mint.
func (f *fixture) mint() *models.UserTokensOutput {
	f.t.Helper()
	out, err := f.mgr.Mint(context.Background(), f.actor)
	if err != nil {
		f.t.Fatalf("Mint: %v", err)
	}
	return out
}

func (f *fixture) verify(token string) error {
	return f.mgr.Verify(context.Background(), token, &models.AccessClaims{})
}

// setKey gives the signing key a status behind the Manager's back.
func (f *fixture) setKey(status models.CryptoKeyStatus) {
	f.t.Helper()
	f.Exec(`UPDATE crypto_keys SET status = $2 WHERE id = $1`, f.key.ID, status)
}

// ── Verify ───────────────────────────────────────────────────────────────

func TestVerifyRejectsBadSignature(t *testing.T) {
	f := newFixture(t)
	out := f.mint()

	err := f.verify(out.AccessToken[:len(out.AccessToken)-2] + "xx")
	if !errors.Is(err, errs.ErrInvalidToken) {
		t.Fatalf("want unauthorized for a tampered token, got %v", err)
	}
}

// ── Mint ─────────────────────────────────────────────────────────────────

// ── Rotate ───────────────────────────────────────────────────────────────

// ── Revoke ───────────────────────────────────────────────────────────────

// ── Concurrent rotation and ended sessions ───────────────────────────────

func TestVerifyCachesSigningKeyAndRespectsTTLAndInvalidation(t *testing.T) {
	f := newFixture(t)
	pair := f.mint()
	err := f.verify(pair.AccessToken)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}

	// Within the cache's TTL the key isn't read again.
	f.setKey(models.CryptoKeyStatusRevoked)
	err = f.verify(pair.AccessToken)
	if err != nil {
		t.Fatalf("Verify with the key cached: %v", err)
	}
	// Past it, it is.
	f.tick(keyCacheTTL + time.Second)
	err = f.verify(pair.AccessToken)
	if !errors.Is(err, errs.ErrSigningKeyRevoked) {
		t.Fatalf("want ErrSigningKeyRevoked after the TTL, got %v", err)
	}

	// Explicit invalidation forces an immediate re-read (e.g. after
	// rotation/revocation).
	f.setKey(models.CryptoKeyStatusActive)
	err = f.verify(pair.AccessToken)
	if err != nil {
		t.Fatalf("a refused key must not be cached: %v", err)
	}
	f.setKey(models.CryptoKeyStatusRevoked)
	f.mgr.InvalidateKeyCache()
	err = f.verify(pair.AccessToken)
	if !errors.Is(err, errs.ErrSigningKeyRevoked) {
		t.Fatalf("want ErrSigningKeyRevoked after invalidation, got %v", err)
	}
}
