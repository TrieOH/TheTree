// Package keys owns signing-key provisioning, proactive rotation, and
// retirement for every scope (the platform and each Project).
//
// Ensure is idempotent and self-healing: it creates missing keys, rotates
// keys that are expired or carry no expiry (legacy NULL), and sweeps retiring
// keys once their grace period has passed. Rotation replaces a key when it has
// at most one RotateInterval of life left, retiring and creating in one
// transaction so there is never a window without an active key.
package keys

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"lib/crypto"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/telemetry"
)

// Config carries the key-policy knobs, resolved once at construction:
// KeyLifetime is the lifetime stamped on newly created keys, RefreshTTL
// is how long a retiring key keeps verifying after rotation (one
// refresh-token lifetime covers every artifact signed by it), and
// RotateInterval is the proactive-rotation lead window — the periodic
// worker runs on the same interval.
type Config struct {
	KeyLifetime    time.Duration
	RefreshTTL     time.Duration
	RotateInterval time.Duration
	Vault          *crypto.Vault // seals each generated private key with the master key
}

// Manager owns key provisioning and rotation for every scope.
type Manager struct {
	db       *sqlc.DB
	cfg      Config
	gen      func() (*crypto.KeyPair, error)
	now      func() time.Time
	onChange func(context.Context)
	tx       database.TxRunner
}

type Option func(*Manager)

// WithClock overrides the Manager's clock so tests can pin rotation
// boundaries instead of sleeping.
func WithClock(now func() time.Time) Option {
	return func(m *Manager) { m.now = now }
}

// WithOnChange runs fn whenever a call creates, rotates or retires a key,
// so every change to the published keys is announced. It is best effort: the keys are already
// stored when fn runs, and fn cannot fail the call.
func WithOnChange(fn func(context.Context)) Option {
	return func(m *Manager) { m.onChange = fn }
}

// WithTx runs each rotation's retire and create in one transaction, so a
// failure part way leaves the old key active. Without it, they run on
// their own.
func WithTx(tx database.TxRunner) Option {
	return func(m *Manager) { m.tx = tx }
}

// WithKeyGen overrides key generation — an internal seam for tests, which
// inject a cheap fixed pair instead of generating real Ed25519 keys sealed
// with the master key.
func WithKeyGen(gen func() (*crypto.KeyPair, error)) Option {
	return func(m *Manager) { m.gen = gen }
}

func NewManager(db *sqlc.DB, cfg Config, opts ...Option) *Manager {
	m := &Manager{
		db:  db,
		cfg: cfg,
		gen: func() (*crypto.KeyPair, error) { return cfg.Vault.GenerateKeyPair(string(models.SigningCryptoKeyType)) },
		now: time.Now,
		tx:  database.NoTx{},
	}
	for _, o := range opts {
		o(m)
	}
	return m
}

// Ensure makes the scope's signing key healthy: it creates one when there is
// none, rotates one that is expired or carries no expiry, and sweeps retiring
// keys whose grace period has elapsed. It is idempotent and safe to run on
// every boot and every worker tick. Rows of the encryption type may still
// exist from before ADR-0036; they are left alone.
func (m *Manager) Ensure(ctx context.Context, scope *uuid.UUID) error {
	ctx, span := telemetry.StartSpan(ctx, "keys.Ensure")
	defer span.End()

	now := m.now()
	active, err := m.db.GetActiveCryptoKey(ctx, sqlc.GetActiveCryptoKeyParams{Type: models.SigningCryptoKeyType, ProjectID: scope})
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return err
	}
	changed, err := m.ensureKey(ctx, scope, active, now)
	if err != nil {
		return err
	}
	swept, err := m.db.SweepRetiringCryptoKeys(ctx, sqlc.SweepRetiringCryptoKeysParams{ProjectID: scope, Before: new(now.Add(-m.cfg.RefreshTTL))})
	if err != nil {
		return err
	}
	if changed || swept > 0 {
		m.notify(ctx)
	}
	return nil
}

// EnsureAll is Ensure for every scope: the platform (nil scope) and every
// Project. It reads the projects and every active key in two queries and
// sweeps all scopes in a third, so its cost does not grow with the number
// of projects; only a scope that is missing a key or due for rotation
// takes more round trips. The periodic rotation worker runs it on each tick;
// a boot runs Start instead, before the router accepts traffic.
func (m *Manager) EnsureAll(ctx context.Context) error {
	ctx, span := telemetry.StartSpan(ctx, "keys.EnsureAll")
	defer span.End()

	projects, err := m.db.ListProjects(ctx)
	if err != nil {
		return err
	}
	active, err := m.db.ListActiveCryptoKeys(ctx)
	if err != nil {
		return err
	}
	now := m.now()
	changed, err := m.provision(ctx, projects, active, now)
	if err != nil {
		return err
	}
	swept, err := m.db.SweepAllRetiringCryptoKeys(ctx, new(now.Add(-m.cfg.RefreshTTL)))
	if err != nil {
		return err
	}
	if changed || swept > 0 {
		m.notify(ctx)
	}
	return nil
}

// Loaded is what EnsureAll reads and sweeps, done by startup in its one batch.
type Loaded struct {
	Projects []models.Project
	Active   []models.CryptoKey
	Swept    int64
}

// SweepBefore is the cutoff of a sweep done now: keys that began retiring
// before it have no valid token left.
func (m *Manager) SweepBefore() time.Time { return m.now().Add(-m.cfg.RefreshTTL) }

// Start is EnsureAll and CheckMasterKey on what startup already loaded: it
// goes to the database only for a scope that needs a key.
func (m *Manager) Start(ctx context.Context, l Loaded) error {
	ctx, span := telemetry.StartSpan(ctx, "keys.Start")
	defer span.End()

	changed, err := m.provision(ctx, l.Projects, l.Active, m.now())
	// The sweep is already committed, so it is announced even when a key fails.
	if changed || l.Swept > 0 {
		m.notify(ctx)
	}
	if err != nil {
		return err
	}
	if !changed {
		for i := range l.Active {
			if k := &l.Active[i]; k.ProjectID == nil && k.Type == models.SigningCryptoKeyType {
				return m.openWithMasterKey(k)
			}
		}
	}
	return m.CheckMasterKey(ctx)
}

// provision makes the keys of the platform and every project healthy, given
// every active key. It reports whether it created one, also when it fails.
func (m *Manager) provision(ctx context.Context, projects []models.Project, active []models.CryptoKey, now time.Time) (bool, error) {
	current := make(map[uuid.UUID]*models.CryptoKey, len(projects)+1)
	for i := range active {
		if k := &active[i]; k.Type == models.SigningCryptoKeyType {
			current[scopeOf(k.ProjectID)] = k
		}
	}

	scopes := make([]*uuid.UUID, 0, len(projects)+1)
	scopes = append(scopes, nil)
	for i := range projects {
		scopes = append(scopes, &projects[i].ID)
	}

	changed := false
	for _, scope := range scopes {
		c, err := m.ensureKey(ctx, scope, current[scopeOf(scope)], now)
		if err != nil {
			return changed, err
		}
		changed = changed || c
	}
	return changed, nil
}

// CheckMasterKey opens the platform's active signing key with the vault. A
// wrong ENCRYPTION_KEY passes crypto.NewVault, which checks only its format,
// and nothing else opens a private key until the first login; checking at
// boot turns that first failed login into a failed boot.
func (m *Manager) CheckMasterKey(ctx context.Context) error {
	key, err := m.db.GetActiveCryptoKey(ctx, sqlc.GetActiveCryptoKeyParams{Type: models.SigningCryptoKeyType})
	if err != nil {
		return err
	}
	return m.openWithMasterKey(key)
}

func (m *Manager) openWithMasterKey(key *models.CryptoKey) error {
	_, err := m.cfg.Vault.DecryptPrivateKey(key.EncryptedPrivateKey)
	if err != nil {
		return fmt.Errorf("ENCRYPTION_KEY can't open the stored keys, so it isn't the key they were sealed with: %w", err)
	}
	return nil
}

// ensureKey makes one scope's signing key healthy, given its active one (nil
// when there is none). It reports whether it created a key.
func (m *Manager) ensureKey(ctx context.Context, scope *uuid.UUID, active *models.CryptoKey, now time.Time) (bool, error) {
	if active != nil && !m.needsRotation(active, now) {
		return false, nil
	}
	// Generate before any write: it touches no database, so the transaction
	// below stays short.
	pair, err := m.gen()
	if err != nil {
		return false, err
	}
	if active == nil {
		err = m.create(ctx, scope, pair, now)
		if errors.Is(err, errs.ErrActiveCryptoKeyTaken) {
			// An overlapping run made the scope's key first: the unique
			// index on active keys refused this one, and the scope is
			// healthy. Inside a caller's transaction this cannot happen:
			// only that transaction can see its new project.
			return false, nil
		}
		return err == nil, err
	}
	// Retire and create are one transaction: a create that fails rolls the
	// retire back, so the scope never loses its active key. Retire is
	// conditional (active → retiring): a concurrent worker that already
	// retired the key makes it a no-op, and we skip creation.
	created := false
	err = m.inTx(ctx, func(ctx context.Context) error {
		rotated, err := m.db.RetireCryptoKey(ctx, sqlc.RetireCryptoKeyParams{ID: active.ID, RotatedAt: &now})
		if err != nil || rotated == 0 {
			return err
		}
		created = true
		return m.create(ctx, scope, pair, now)
	})
	if errors.Is(err, errs.ErrActiveCryptoKeyTaken) {
		// Rolled back: another run's key is the scope's active one. A rival
		// sees the retired key as active until this commits, so it should
		// not get here; if it does, the scope is still healthy.
		return false, nil
	}
	return created && err == nil, err
}

// inTx runs fn in a transaction, or in the caller's when ctx already
// carries one (project creation provisions keys inside its own).
func (m *Manager) inTx(ctx context.Context, fn func(context.Context) error) error {
	if ctx.Value(database.TxKeyValue) != nil {
		return fn(ctx)
	}
	return m.tx.WithinTx(ctx, fn)
}

// scopeOf keys a scope in a map: uuid.Nil() stands for the platform.
func scopeOf(scope *uuid.UUID) uuid.UUID {
	if scope == nil {
		return uuid.Nil()
	}
	return *scope
}

func (m *Manager) notify(ctx context.Context) {
	if m.onChange != nil {
		m.onChange(ctx)
	}
}

// needsRotation reports whether the active key must be rotated: it is
// already expired, carries no expiry (legacy provisioning — rotate it
// once so it gets a real lifetime), or has at most one RotateInterval of
// life left — the proactive lead window. At exactly one interval it
// rotates: the next run may come a full interval later, when the key would
// already have expired.
func (m *Manager) needsRotation(key *models.CryptoKey, now time.Time) bool {
	if key.ExpiresAt == nil {
		return true
	}
	return !now.Add(m.cfg.RotateInterval).Before(*key.ExpiresAt)
}

func (m *Manager) create(ctx context.Context, scope *uuid.UUID, pair *crypto.KeyPair, now time.Time) error {
	_, err := m.db.CreateCryptoKey(ctx, sqlc.CreateCryptoKeyParams{
		ProjectID:           scope,
		Type:                models.SigningCryptoKeyType,
		PublicKey:           pair.Public,
		EncryptedPrivateKey: pair.EncryptedPrivate,
		Algorithm:           pair.Algorithm,
		ExpiresAt:           new(now.Add(m.cfg.KeyLifetime)),
	})
	return err
}
