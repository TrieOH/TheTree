package keys

import (
	"context"
	"testing"
	"time"
	"uuid"

	"IdentityX/models"
	"IdentityX/ports"
	"lib/crypto"

	"github.com/ovechkin-dm/mockio/v2/mock"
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
	mgr      *Manager
	keys     ports.CryptoKeysRepo
	projects ports.ProjectRepo
	now      time.Time
	ctx      context.Context
	// changes counts the OnChange notifications.
	changes int
}

// newFixture wires a Manager over Mockio repos. Unstubbed calls answer
// with zero values: no active key, nothing swept, and Retire reporting
// false (another worker already retired the key).
func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctrl := mock.NewMockController(t)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	f := &fixture{
		keys:     mock.Mock[ports.CryptoKeysRepo](ctrl),
		projects: mock.Mock[ports.ProjectRepo](ctrl),
		now:      now,
		ctx:      context.Background(),
	}
	f.mgr = NewManager(f.keys, f.projects, testConfig(),
		WithClock(func() time.Time { return now }),
		WithKeyGen(func(models.CryptoKeyType) (*crypto.KeyPair, error) {
			return &crypto.KeyPair{Public: "pub", EncryptedPrivate: "enc", Algorithm: "test"}, nil
		}),
		WithOnChange(func(context.Context) { f.changes++ }),
	)
	return f
}

func (f *fixture) mustEnsure(t *testing.T, scope *uuid.UUID) {
	t.Helper()
	err := f.mgr.Ensure(f.ctx, scope)
	if err != nil {
		t.Fatalf("Ensure: %v", err)
	}
}

func (f *fixture) mustEnsureAll(t *testing.T) {
	t.Helper()
	err := f.mgr.EnsureAll(f.ctx)
	if err != nil {
		t.Fatalf("EnsureAll: %v", err)
	}
}

// active makes GetActive return a key of the type in the scope, expiring
// at expiresAt (nil for a legacy key with no expiry).
func (f *fixture) active(scope *uuid.UUID, typ models.CryptoKeyType, expiresAt *time.Time) *models.CryptoKey {
	k := key(scope, typ, expiresAt)
	_ = mock.When(f.keys.GetActive(mock.AnyContext(), mock.Equal(typ), mock.Equal(scope))).ThenReturn(k, nil)
	return k
}

// retire makes Retire on the key report rotated.
func (f *fixture) retire(k *models.CryptoKey, rotated bool) {
	_ = mock.When(f.keys.Retire(mock.AnyContext(), mock.Equal(k.ID), mock.Equal(f.now))).ThenReturn(rotated, nil)
}

// healthy is a fresh active key of every type in each scope, as ListActive
// returns them.
func (f *fixture) healthy(scopes ...*uuid.UUID) []models.CryptoKey {
	far := new(f.now.Add(testKeyLifetime))
	out := make([]models.CryptoKey, 0, len(keyTypes)*len(scopes))
	for _, scope := range scopes {
		for _, typ := range keyTypes {
			out = append(out, *key(scope, typ, far))
		}
	}
	return out
}

func (f *fixture) verifyCreated(t *testing.T, times int, scope *uuid.UUID, typ models.CryptoKeyType) {
	t.Helper()
	expires := new(f.now.Add(testKeyLifetime))
	_, _ = mock.Verify(f.keys, mock.Times(times)).
		Create(mock.AnyContext(), mock.Equal(scope), mock.Any[*crypto.KeyPair](), mock.Equal(string(typ)), mock.Equal(expires))
}

func key(scope *uuid.UUID, typ models.CryptoKeyType, expiresAt *time.Time) *models.CryptoKey {
	return &models.CryptoKey{
		ID: uuid.New(), ProjectID: scope, Type: typ, Status: models.CryptoKeyStatusActive,
		PublicKey: "pub", EncryptedPrivateKey: "enc", Algorithm: "test", ExpiresAt: expiresAt,
	}
}

func projectsWith(ids ...uuid.UUID) []models.Project {
	out := make([]models.Project, 0, len(ids))
	for _, id := range ids {
		out = append(out, models.Project{ID: id})
	}
	return out
}

// ── Ensure: creation ─────────────────────────────────────────────────────

func TestEnsureCreatesTheKeyWhenMissing(t *testing.T) {
	f := newFixture(t)
	scope := new(uuid.New())

	f.mustEnsure(t, scope)

	for _, typ := range keyTypes {
		f.verifyCreated(t, 1, scope, typ)
	}
}

func TestEnsureCreatesPlatformKeysWhenMissing(t *testing.T) {
	f := newFixture(t)

	f.mustEnsure(t, nil)

	f.verifyCreated(t, 1, nil, models.SigningCryptoKeyType)
}

func TestEnsureIsIdempotent(t *testing.T) {
	// a scope whose keys are healthy is left alone: no writes, no notify
	f := newFixture(t)
	scope := new(uuid.New())
	far := new(f.now.Add(testKeyLifetime))
	for _, typ := range keyTypes {
		f.active(scope, typ, far)
	}

	f.mustEnsure(t, scope)

	_, _ = mock.Verify(f.keys, mock.Never()).Create(mock.AnyContext(), mock.Any[*uuid.UUID](), mock.Any[*crypto.KeyPair](), mock.Any[string](), mock.Any[*time.Time]())
	_, _ = mock.Verify(f.keys, mock.Never()).Retire(mock.AnyContext(), mock.Any[uuid.UUID](), mock.Any[time.Time]())
	if f.changes != 0 {
		t.Fatalf("changes = %d, want 0", f.changes)
	}
}

// ── Ensure: rotation ─────────────────────────────────────────────────────

func TestEnsureRotatesExpiredKey(t *testing.T) {
	f := newFixture(t)
	scope := new(uuid.New())
	expired := new(f.now.Add(-time.Hour))
	old := f.active(scope, models.SigningCryptoKeyType, expired)
	f.retire(old, true)

	f.mustEnsure(t, scope)

	_, _ = mock.Verify(f.keys, mock.Once()).Retire(mock.AnyContext(), mock.Equal(old.ID), mock.Equal(f.now))
	f.verifyCreated(t, 1, scope, models.SigningCryptoKeyType)
}

func TestEnsureRotatesLegacyNilExpiry(t *testing.T) {
	// a legacy key with no expiry is rotated, and its replacement gets a
	// real lifetime, so it is never rotated again for that reason
	f := newFixture(t)
	scope := new(uuid.New())
	old := f.active(scope, models.SigningCryptoKeyType, nil)
	f.retire(old, true)

	f.mustEnsure(t, scope)

	_, _ = mock.Verify(f.keys, mock.Once()).Retire(mock.AnyContext(), mock.Equal(old.ID), mock.Equal(f.now))
	f.verifyCreated(t, 1, scope, models.SigningCryptoKeyType)
}

func TestEnsureDoesNotRotateFreshKey(t *testing.T) {
	f := newFixture(t)
	scope := new(uuid.New())
	far := new(f.now.Add(testKeyLifetime))
	f.active(scope, models.SigningCryptoKeyType, far)

	f.mustEnsure(t, scope)

	_, _ = mock.Verify(f.keys, mock.Never()).Retire(mock.AnyContext(), mock.Any[uuid.UUID](), mock.Any[time.Time]())
	f.verifyCreated(t, 0, scope, models.SigningCryptoKeyType)
}

func TestEnsureRotatesWhenRemainingWithinInterval(t *testing.T) {
	f := newFixture(t)
	scope := new(uuid.New())
	soon := new(f.now.Add(testRotateInterval - time.Minute))
	old := f.active(scope, models.SigningCryptoKeyType, soon)
	f.retire(old, true)

	f.mustEnsure(t, scope)

	f.verifyCreated(t, 1, scope, models.SigningCryptoKeyType)
}

// ── Ensure: sweep ────────────────────────────────────────────────────────

func TestEnsureSweepsRetiringAfterGrace(t *testing.T) {
	// the sweep cutoff is one RefreshTTL ago: keys rotated before it have no
	// valid token left (the repo applies the cutoff; the oracle test runs it)
	f := newFixture(t)
	scope := new(uuid.New())

	f.mustEnsure(t, scope)

	_, _ = mock.Verify(f.keys, mock.Once()).SweepRetiring(mock.AnyContext(), mock.Equal(scope), mock.Equal(f.now.Add(-testRefreshTTL)))
}

// ── Ensure: concurrency ──────────────────────────────────────────────────

func TestEnsureSkipsCreationWhenRetireLostRace(t *testing.T) {
	f := newFixture(t)
	scope := new(uuid.New())
	expired := new(f.now.Add(-time.Hour))
	old := f.active(scope, models.SigningCryptoKeyType, expired)
	// a concurrent worker already retired the active key: Retire reports
	// false, so Ensure must not create a replacement (the other worker did)
	f.retire(old, false)

	f.mustEnsure(t, scope)

	f.verifyCreated(t, 0, scope, models.SigningCryptoKeyType)
}

// ── EnsureAll ────────────────────────────────────────────────────────────

func TestEnsureAllCoversPlatformAndEveryProject(t *testing.T) {
	pid1, pid2 := uuid.New(), uuid.New()
	f := newFixture(t)
	_ = mock.When(f.projects.ListAll(mock.AnyContext())).ThenReturn(projectsWith(pid1, pid2), nil)

	f.mustEnsureAll(t)

	for _, scope := range []*uuid.UUID{nil, &pid1, &pid2} {
		for _, typ := range keyTypes {
			f.verifyCreated(t, 1, scope, typ)
		}
	}
}

func TestEnsureAllMakesNoPerScopeCalls(t *testing.T) {
	ids := make([]uuid.UUID, 0, 20)
	for range 20 {
		ids = append(ids, uuid.New())
	}
	f := newFixture(t)
	_ = mock.When(f.projects.ListAll(mock.AnyContext())).ThenReturn(projectsWith(ids...), nil)

	f.mustEnsureAll(t)

	_, _ = mock.Verify(f.keys, mock.Never()).GetActive(mock.AnyContext(), mock.Any[models.CryptoKeyType](), mock.Any[*uuid.UUID]())
	_, _ = mock.Verify(f.keys, mock.Never()).SweepRetiring(mock.AnyContext(), mock.Any[*uuid.UUID](), mock.Any[time.Time]())
}

func TestEnsureAllSweepsEveryScope(t *testing.T) {
	f := newFixture(t)
	_ = mock.When(f.projects.ListAll(mock.AnyContext())).ThenReturn(projectsWith(uuid.New()), nil)

	f.mustEnsureAll(t)

	_, _ = mock.Verify(f.keys, mock.Once()).SweepAllRetiring(mock.AnyContext(), mock.Equal(f.now.Add(-testRefreshTTL)))
}

func TestEnsureAllNotifiesOnlyWhenKeysChange(t *testing.T) {
	pid := uuid.New()
	cases := []struct {
		name    string
		active  bool
		swept   int64
		changes int
	}{
		{"provisioning", false, 0, 1},
		{"nothing to do", true, 0, 0},
		{"a sweep alone", true, 1, 1}, // a sweep changes the published keys too
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			_ = mock.When(f.projects.ListAll(mock.AnyContext())).ThenReturn(projectsWith(pid), nil)
			if tc.active {
				_ = mock.When(f.keys.ListActive(mock.AnyContext())).ThenReturn(f.healthy(nil, &pid), nil)
			}
			_ = mock.When(f.keys.SweepAllRetiring(mock.AnyContext(), mock.Any[time.Time]())).ThenReturn(tc.swept, nil)

			f.mustEnsureAll(t)

			if f.changes != tc.changes {
				t.Fatalf("changes = %d, want %d", f.changes, tc.changes)
			}
		})
	}
}

func TestEnsureNotifiesWhenItCreates(t *testing.T) {
	f := newFixture(t)

	f.mustEnsure(t, new(uuid.New()))

	if f.changes != 1 {
		t.Fatalf("changes = %d, want 1", f.changes)
	}
}
