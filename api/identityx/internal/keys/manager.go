// Package keys owns the key lifecycle for IdentityX: every scope — the
// platform, or a Project — always has active signing (Ed25519) and
// encryption (RSA-4096) keys with a real lifetime. The Token-lifecycle
// module verifies against keys but never creates them; projects,
// organizations, boot, and the periodic rotation worker all cross this
// seam instead of reaching into the repo.
//
// Ensure is idempotent and self-healing: it creates missing keys, rotates
// keys that are expired or carry no expiry (the legacy provisioning path
// stamped NULL), and sweeps retiring keys once their grace period has
// passed. Rotation is proactive — a key is replaced when it has at most
// one worker interval of life left — and a rotation's retire and create
// are one transaction, so there is never a window with no valid active
// key. A unique index allows one active key per scope and type.
package keys

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/models"
	"IdentityX/ports"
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
	keys     ports.CryptoKeysRepo
	projects ports.ProjectRepo
	cfg      Config
	gen      func(models.CryptoKeyType) (*crypto.KeyPair, error)
	now      func() time.Time
	onChange func(context.Context)
	tx       database.TxRunner
}

// Option configures a Manager at construction.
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
// inject a cheap fixed pair instead of generating real Ed25519/RSA-4096
// keys sealed with the master key.
func WithKeyGen(gen func(models.CryptoKeyType) (*crypto.KeyPair, error)) Option {
	return func(m *Manager) { m.gen = gen }
}

func NewManager(keys ports.CryptoKeysRepo, projects ports.ProjectRepo, cfg Config, opts ...Option) *Manager {
	m := &Manager{
		keys:     keys,
		projects: projects,
		cfg:      cfg,
		gen:      func(t models.CryptoKeyType) (*crypto.KeyPair, error) { return cfg.Vault.GenerateKeyPair(string(t)) },
		now:      time.Now,
		tx:       database.NoTx{},
	}
	for _, o := range opts {
		o(m)
	}
	return m
}

// keyTypes are the key types every scope is provisioned with. Encryption
// keys have no consumer today (OAuth secrets are sealed with the master
// key) but are kept symmetric so a future envelope-encryption consumer
// finds a ready lifecycle.
var keyTypes = []models.CryptoKeyType{models.SigningCryptoKeyType, models.EncryptionCryptoKeyType}

// Ensure makes the scope's keys healthy: for each key type it creates a
// fresh active key when none exists, rotates an active key that is
// expired or carries no expiry, and sweeps retiring keys whose grace
// period has elapsed. It is idempotent and safe to run on every boot and
// every worker tick.
func (m *Manager) Ensure(ctx context.Context, scope *uuid.UUID) error {
	ctx, span := telemetry.StartSpan(ctx, "keys.Ensure")
	defer span.End()

	now := m.now()
	changed := false
	for _, t := range keyTypes {
		active, err := m.keys.GetActive(ctx, t, scope)
		if err != nil && !errors.Is(err, database.ErrNotFound) {
			return err
		}
		c, err := m.ensureType(ctx, scope, t, active, now)
		if err != nil {
			return err
		}
		changed = changed || c
	}
	swept, err := m.sweep(ctx, scope, now)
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

	projects, err := m.projects.ListAll(ctx)
	if err != nil {
		return err
	}
	active, err := m.keys.ListActive(ctx)
	if err != nil {
		return err
	}
	scopes := make([]uuid.UUID, len(projects))
	for i := range projects {
		scopes[i] = projects[i].ID
	}
	now := m.now()
	changed, err := m.provision(ctx, scopes, active, now)
	if err != nil {
		return err
	}
	swept, err := m.keys.SweepAllRetiring(ctx, now.Add(-m.cfg.RefreshTTL))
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
	Projects []uuid.UUID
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
func (m *Manager) provision(ctx context.Context, projects []uuid.UUID, active []models.CryptoKey, now time.Time) (bool, error) {
	current := make(map[uuid.UUID]map[models.CryptoKeyType]*models.CryptoKey, len(projects)+1)
	for i := range active {
		k := &active[i]
		id := scopeOf(k.ProjectID)
		if current[id] == nil {
			current[id] = make(map[models.CryptoKeyType]*models.CryptoKey, len(keyTypes))
		}
		current[id][k.Type] = k
	}

	scopes := make([]*uuid.UUID, 0, len(projects)+1)
	scopes = append(scopes, nil)
	for i := range projects {
		scopes = append(scopes, &projects[i])
	}

	changed := false
	for _, scope := range scopes {
		for _, t := range keyTypes {
			c, err := m.ensureType(ctx, scope, t, current[scopeOf(scope)][t], now)
			if err != nil {
				return changed, err
			}
			changed = changed || c
		}
	}
	return changed, nil
}

// CheckMasterKey opens the platform's active signing key with the vault. A
// wrong ENCRYPTION_KEY passes crypto.NewVault, which checks only its format,
// and nothing else opens a private key until the first login; checking at
// boot turns that first failed login into a failed boot.
func (m *Manager) CheckMasterKey(ctx context.Context) error {
	key, err := m.keys.GetActive(ctx, models.SigningCryptoKeyType, nil)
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

// ensureType makes one key type of one scope healthy, given its active key
// (nil when there is none). It reports whether it created a key.
func (m *Manager) ensureType(ctx context.Context, scope *uuid.UUID, t models.CryptoKeyType, active *models.CryptoKey, now time.Time) (bool, error) {
	if active != nil && !m.needsRotation(active, now) {
		return false, nil
	}
	// Generate before any write: it is slow (RSA-4096 takes a second) and
	// touches no database, so the transaction below stays short.
	pair, err := m.gen(t)
	if err != nil {
		return false, err
	}
	if active == nil {
		err = m.create(ctx, scope, t, pair, now)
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
		rotated, err := m.keys.Retire(ctx, active.ID, now)
		if err != nil || !rotated {
			return err
		}
		created = true
		return m.create(ctx, scope, t, pair, now)
	})
	if errors.Is(err, errs.ErrActiveCryptoKeyTaken) {
		// Rolled back: another run's key is the scope's active one. A rival
		// sees the retired key as active until this commits, so it should
		// not get here; if it does, the scope is still healthy.
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return created, nil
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

// notify tells the OnChange hook that keys were created, rotated or
// retired, so copies of the public keys held elsewhere can be dropped.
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

// create persists pair as the scope's fresh active key of the type,
// stamped with the configured lifetime.
func (m *Manager) create(ctx context.Context, scope *uuid.UUID, t models.CryptoKeyType, pair *crypto.KeyPair, now time.Time) error {
	expires := now.Add(m.cfg.KeyLifetime)
	_, err := m.keys.Create(ctx, scope, pair, string(t), &expires)
	return err
}

// sweep retires the scope's keys whose grace period has elapsed: one
// RefreshTTL after rotation, no valid token signed by them remains.
func (m *Manager) sweep(ctx context.Context, scope *uuid.UUID, now time.Time) (int64, error) {
	return m.keys.SweepRetiring(ctx, scope, now.Add(-m.cfg.RefreshTTL))
}
