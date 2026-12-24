package keys

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"
	"lib/crypto"

	"github.com/TrieOH/ts/kit/database"
)

const (
	testKeyLifetime    = 168 * time.Hour
	testRefreshTTL     = 7 * time.Hour
	testRotateInterval = 1 * time.Hour
)

func testConfig() Config {
	return Config{KeyLifetime: testKeyLifetime, RefreshTTL: testRefreshTTL, RotateInterval: testRotateInterval}
}

// ── fixture ──────────────────────────────────────────────────────────────

type fixture struct {
	*testseed.World

	t     *testing.T
	mgr   *Manager
	scope *uuid.UUID // a project
	now   time.Time
	ctx   context.Context
	// changes counts the OnChange notifications.
	changes int
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	w := testseed.New(t)
	f := &fixture{World: w, t: t, scope: &w.AProject("acme").ID, now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), ctx: context.Background()}
	f.mgr = f.manager(w)
	return f
}

// manager is a Manager on w, at the fixture's time.
func (f *fixture) manager(w *testseed.World) *Manager {
	return NewManager(w.DB, testConfig(), WithTx(w.Tx),
		WithClock(func() time.Time { return f.now }),
		WithKeyGen(func() (*crypto.KeyPair, error) {
			return &crypto.KeyPair{Public: "pub", EncryptedPrivate: "enc", Algorithm: "test"}, nil
		}),
		WithOnChange(func(context.Context) { f.changes++ }),
	)
}

func (f *fixture) mustEnsure(scope *uuid.UUID) {
	f.t.Helper()
	err := f.mgr.Ensure(f.ctx, scope)
	if err != nil {
		f.t.Fatalf("Ensure: %v", err)
	}
}

func (f *fixture) mustEnsureAll() {
	f.t.Helper()
	err := f.mgr.EnsureAll(f.ctx)
	if err != nil {
		f.t.Fatalf("EnsureAll: %v", err)
	}
}

// active stores the scope's active key, expiring at expiresAt (nil for a
// legacy key with no expiry).
func (f *fixture) active(scope *uuid.UUID, expiresAt *time.Time) *models.CryptoKey {
	f.t.Helper()
	key, err := f.DB.CreateCryptoKey(f.ctx, sqlc.CreateCryptoKeyParams{
		ProjectID: scope, Type: models.SigningCryptoKeyType, PublicKey: "old", EncryptedPrivateKey: "enc", Algorithm: "test", ExpiresAt: expiresAt,
	})
	if err != nil {
		f.t.Fatalf("seed key: %v", err)
	}
	return key
}

// retiring stores a key of the scope that was rotated at rotatedAt.
func (f *fixture) retiring(scope *uuid.UUID, rotatedAt time.Time) *models.CryptoKey {
	f.t.Helper()
	key := f.active(scope, nil)
	f.Exec(`UPDATE crypto_keys SET status = 'retiring', rotated_at = $2 WHERE id = $1`, key.ID, rotatedAt)
	return key
}

func (f *fixture) far() *time.Time { return new(f.now.Add(testKeyLifetime)) }

// is checks that a key has a status.
func (f *fixture) is(key *models.CryptoKey, want models.CryptoKeyStatus) {
	f.t.Helper()
	got, err := f.DB.GetCryptoKeyByID(f.ctx, key.ID)
	if err != nil {
		f.t.Fatalf("read key: %v", err)
	}
	if got.Status != want {
		f.t.Fatalf("the key is %s, want %s", got.Status, want)
	}
}

// current is the scope's active key, nil when there is none.
func (f *fixture) current(scope *uuid.UUID) *models.CryptoKey {
	f.t.Helper()
	key, err := f.DB.GetActiveCryptoKey(f.ctx, sqlc.GetActiveCryptoKeyParams{Type: models.SigningCryptoKeyType, ProjectID: scope})
	if errors.Is(err, database.ErrNotFound) {
		return nil
	}
	if err != nil {
		f.t.Fatalf("read active key: %v", err)
	}
	return key
}

// created checks that the scope's active key was made now, for a lifetime.
func (f *fixture) created(scope *uuid.UUID) {
	f.t.Helper()
	key := f.current(scope)
	if key == nil || key.PublicKey != "pub" || key.ExpiresAt == nil || !key.ExpiresAt.Equal(*f.far()) {
		f.t.Fatalf("the active key is %+v, want one made now", key)
	}
}

func (f *fixture) count() int {
	f.t.Helper()
	return testseed.Read[int](f.World, `SELECT count(*) FROM crypto_keys`)
}

// ── Ensure: creation ─────────────────────────────────────────────────────

func TestEnsureCreatesTheKeyWhenMissing(t *testing.T) {
	f := newFixture(t)
	for _, scope := range []*uuid.UUID{f.scope, nil} {
		f.mustEnsure(scope)
		f.created(scope)
	}
	if f.changes != 2 {
		t.Fatalf("changes = %d, want 2", f.changes)
	}
}

func TestEnsureIsIdempotent(t *testing.T) {
	// a scope whose key is healthy is left alone: no writes, no notify
	f := newFixture(t)
	key := f.active(f.scope, f.far())

	f.mustEnsure(f.scope)

	f.is(key, models.CryptoKeyStatusActive)
	if f.count() != 1 {
		t.Fatalf("there are %d keys, want the one there was", f.count())
	}
	if f.changes != 0 {
		t.Fatalf("changes = %d, want 0", f.changes)
	}
}

// ── Ensure: rotation ─────────────────────────────────────────────────────

func TestEnsureRotates(t *testing.T) {
	for name, expires := range map[string]func(now time.Time) *time.Time{
		"an expired key": func(now time.Time) *time.Time { return new(now.Add(-time.Hour)) },
		"a key with less than an interval of life": func(now time.Time) *time.Time { return new(now.Add(testRotateInterval - time.Minute)) },
		// its replacement gets a real lifetime, so it is never rotated
		// again for that reason
		"a legacy key with no expiry": func(time.Time) *time.Time { return nil },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			old := f.active(f.scope, expires(f.now))

			f.mustEnsure(f.scope)

			f.is(old, models.CryptoKeyStatusRetiring)
			f.created(f.scope)
		})
	}
}

// ── Ensure: sweep ────────────────────────────────────────────────────────

// The sweep's cutoff is one RefreshTTL ago: keys rotated before it have no
// valid token left.
func TestEnsureSweepsRetiringAfterGrace(t *testing.T) {
	f := newFixture(t)
	past := f.retiring(f.scope, f.now.Add(-testRefreshTTL-time.Second))
	within := f.retiring(f.scope, f.now.Add(-testRefreshTTL))
	elsewhere := f.retiring(nil, f.now.Add(-testRefreshTTL-time.Second))

	f.mustEnsure(f.scope)

	f.is(past, models.CryptoKeyStatusRetired)
	f.is(within, models.CryptoKeyStatusRetiring)
	f.is(elsewhere, models.CryptoKeyStatusRetiring)
}

// ── Ensure: concurrency ──────────────────────────────────────────────────

func TestEnsureSkipsCreationWhenRetireLostRace(t *testing.T) {
	f := newFixture(t)
	old := f.active(f.scope, new(f.now.Add(-time.Hour)))
	// a concurrent worker retires the active key right before this one does,
	// so this one must not create a replacement (the other worker will)
	f.mgr = f.manager(f.Hook(func(sql string) error {
		if testseed.IsQuery(sql, "RetireCryptoKey") {
			f.Exec(`UPDATE crypto_keys SET status = 'retiring', rotated_at = NOW() WHERE id = $1`, old.ID)
		}
		return nil
	}))

	f.mustEnsure(f.scope)

	if key := f.current(f.scope); key != nil {
		t.Fatalf("made %+v, want nothing", key)
	}
}

// ── EnsureAll ────────────────────────────────────────────────────────────

func TestEnsureAllCoversPlatformAndEveryProject(t *testing.T) {
	f := newFixture(t)
	other := &f.AProject("other").ID

	f.mustEnsureAll()

	for _, scope := range []*uuid.UUID{nil, f.scope, other} {
		f.created(scope)
	}
}

// Its cost doesn't grow with the number of projects.
func TestEnsureAllMakesNoPerScopeCalls(t *testing.T) {
	f := newFixture(t)
	f.active(nil, f.far())
	f.active(f.scope, f.far())
	for _, slug := range []string{"one", "two", "three", "four", "five"} {
		f.active(&f.AProject(slug).ID, f.far())
	}
	queries := 0
	f.mgr = f.manager(f.Hook(func(string) error {
		queries++
		return nil
	}))

	f.mustEnsureAll()

	if queries != 3 {
		t.Fatalf("made %d queries, want 3: the projects, the active keys, the sweep", queries)
	}
}

func TestEnsureAllSweepsEveryScope(t *testing.T) {
	f := newFixture(t)
	before := f.now.Add(-testRefreshTTL - time.Second)
	keys := []*models.CryptoKey{f.retiring(nil, before), f.retiring(f.scope, before)}

	f.mustEnsureAll()

	for _, key := range keys {
		f.is(key, models.CryptoKeyStatusRetired)
	}
}

func TestEnsureAllNotifiesOnlyWhenKeysChange(t *testing.T) {
	cases := []struct {
		name    string
		seed    func(f *fixture)
		changes int
	}{
		{"provisioning", func(*fixture) {}, 1},
		{"nothing to do", func(f *fixture) {
			f.active(nil, f.far())
			f.active(f.scope, f.far())
		}, 0},
		// a sweep changes the published keys too
		{"a sweep alone", func(f *fixture) {
			f.retiring(nil, f.now.Add(-testRefreshTTL-time.Second))
			f.active(nil, f.far())
			f.active(f.scope, f.far())
		}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.seed(f)
			f.mustEnsureAll()
			if f.changes != tc.changes {
				t.Fatalf("changes = %d, want %d", f.changes, tc.changes)
			}
		})
	}
}

// ── a failed rotation ────────────────────────────────────────────────────

// Retire and create are one transaction: the scope never loses its key.
func TestEnsureKeepsTheOldKeyWhenItsReplacementFails(t *testing.T) {
	f := newFixture(t)
	old := f.active(f.scope, new(f.now.Add(-time.Hour)))
	down := errors.New("connection reset")
	f.mgr = f.manager(f.Hook(func(sql string) error {
		if testseed.IsQuery(sql, "CreateCryptoKey") {
			return down
		}
		return nil
	}))

	err := f.mgr.Ensure(f.ctx, f.scope)
	if !errors.Is(err, down) {
		t.Fatalf("got %v, want %v", err, down)
	}
	f.is(old, models.CryptoKeyStatusActive)
	if f.changes != 0 {
		t.Fatalf("announced a change that didn't happen")
	}
}
