package sessions

import (
	"context"
	"errors"
	"testing"
	"time"

	"IdentityX/gen/cachetags"
	"IdentityX/gen/errs"
	"IdentityX/internal/testsetup"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/cache"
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
	*testsetup.World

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
	w, clock := testsetup.At(t, now)
	f := &fixture{World: w, t: t, now: now, clock: clock, key: w.SigningKey(nil), actor: w.Actor("actor@trieoh.com")}
	f.mgr = NewManager(w.DB, Config{
		Issuer:     testIssuer,
		AccessTTL:  testAccessTTL,
		RefreshTTL: testRefreshTTL,
		Vault:      testsetup.Vault,
	}, WithClock(func() time.Time { return f.now }))
	return f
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

func TestVerifyCachesSigningKey(t *testing.T) {
	f := newFixture(t)
	pair := f.mint()
	err := f.verify(pair.AccessToken)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}

	// While it's cached, the key isn't read again.
	f.setKey(models.CryptoKeyStatusRevoked)
	err = f.verify(pair.AccessToken)
	if err != nil {
		t.Fatalf("Verify with the key cached: %v", err)
	}
	cache.Forget(context.Background(), cachetags.SigningKeys)
	err = f.verify(pair.AccessToken)
	if !errors.Is(err, errs.ErrSigningKeyRevoked) {
		t.Fatalf("want ErrSigningKeyRevoked once it's read again, got %v", err)
	}
}
