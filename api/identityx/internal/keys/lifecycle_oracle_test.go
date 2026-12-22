package keys

// Oracle: the signing-key lifecycle.
//
// Owns Ensure and EnsureAll on Manager, and the key-facing part of
// tokens.Manager: Mint's choice of key, Verify's key refusals and JWKS. It
// generates sequences of worker ticks, single-scope runs, new projects,
// overlapping runs, injected database failures, logins, operator
// revocations, forged tokens and clock steps over a fake key store that
// behaves like crypto_keys.sql, and checks after every step.
//
// Laws (approved by Sophia Hoffmann, MintzyG, 2026-12-08):
//
//  K1 Never without a key. For every sequence of Ensure and EnsureAll
//     calls, including ones where a write fails part way, a scope that had
//     an active key of a type still has one afterwards.
//     Authority: package doc ("never a window with no valid active key"),
//     and decision (finding 1): a rotation's retire and create are one
//     transaction.
//
//  K2 Exactly one. For every interleaving of overlapping runs, each scope
//     has at most one active key per type, and a run that loses a race to
//     create one succeeds as if it had made it.
//     Authority: package doc ("always has active signing ... keys"), the
//     Retire port doc, and decision (finding 2): a unique index on active
//     keys per scope and type.
//
//  K3 A real lifetime. After every successful run at time t, every scope it
//     covers has exactly one active key per type, each with more than
//     RotateInterval of life left, and every retiring key whose grace has
//     passed is retired.
//     Authority: package doc, the needsRotation doc, decision (finding 4):
//     rotate with at most one interval left.
//
//  K4 Grace. For every token Mint signs, its key never causes a refusal
//     before the token expires (unless an operator revoked the key), and no
//     key is retired before rotated_at + RefreshTTL.
//     Authority: the sweep and Config docs.
//
//  K5 JWKS tells the truth. For every scope, JWKS lists the key of every
//     live token the scope signed, and never a retired or revoked key.
//     Authority: the GetActiveSigningKeys SQL comment and the JWKS doc.
//
//  K6 Idempotent, and announced. A second Ensure at the same instant
//     changes nothing; onChange fires exactly when a run created, rotated or
//     retired a key.
//     Authority: the Ensure and WithOnChange docs.
//
//  K7 The right refusal for a key. For every unexpired token, a missing
//     key is ErrOutdatedToken, a retired one ErrSigningKeyRetired, a revoked
//     one ErrSigningKeyRevoked, no or an empty kid ErrMissingKID, and a kid
//     that is not a UUID ErrInvalidKID.
//     Authority: keyForToken's doc and comments.
//
//  K8 Mint never signs with an expired key. When the scope's active signing
//     key is past expires_at, Mint rotates the scope first and signs with
//     the new key; if that rotation fails, Mint signs nothing and errors.
//     Authority: decision, Sophia Hoffmann (MintzyG), 2026-12-08 (finding 3:
//     "this should be loud failure").
//
// Model. The scopes (the platform and each project), the tokens Mint
// signed (scope, key, expiry), the keys an operator revoked, and the clock.
// The fake store is the database; the laws are checked against it and
// against the real managers' answers.
//
// Limits:
//   - Encryption keys use a fixed cheap pair: RSA-4096 takes a second each,
//     and encryption keys have no consumer.
//   - CheckMasterKey is a boot check against the vault.
//   - EnsureAll is also run as a boot runs it (Start), under the same laws.
//   - The SQL itself (and the migration) is checked against the local
//     database, not here.
//   - Mint with no active key at all fails; only an expired key rotates on
//     demand.
//   - Operators revoke only retiring keys here: revoking the active key
//     leaves the scope without one until the next run, by design.
//   - A rotation's create losing to the unique index is unreachable under
//     Postgres: a rival sees the retired key as active until the rotation
//     commits. ensureType still handles it, so the problem check (which
//     reads every insert as able to collide) stays exact.
//   - When a rotation's Retire loses a race, ensureType skips the create.
//     Without that skip the unique index refuses the create and the run
//     still succeeds, so the keys come out the same: the skip only saves a
//     doomed insert, which no law here counts.
//   - Allocation hints (a map's capacity in EnsureAll) change no result.

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/tokens"
	"IdentityX/models"
	"IdentityX/ports"
	"lib/crypto"

	"github.com/TrieOH/ts/kit/database"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"pgregory.net/rapid"
)

const (
	okLifetime = 168 * time.Hour
	okRefresh  = 7 * time.Hour
	okRotate   = 24 * time.Hour
	okAccess   = 15 * time.Minute
)

var okVault = func() *crypto.Vault {
	v, err := crypto.NewVault(strings.Repeat("cd", 32))
	if err != nil {
		panic(err)
	}
	return v
}()

var errInjected = errors.New("injected database failure")

// ── Fake database ────────────────────────────────────────────────────────

// oracleStore behaves like crypto_keys.sql with the unique index on active
// keys per (type, project_id), NULLS NOT DISTINCT. failNext fails the next
// call of that method (for Create, only of failType when set). afterRead
// runs once right after the next GetActive or ListActive read: a rival run
// landing in the middle of this one.
type oracleStore struct {
	rows      []models.CryptoKey
	now       func() time.Time
	failNext  string
	failType  models.CryptoKeyType
	afterRead func()
	blacklist *oracleBlacklist // same database, so same transactions
}

var keysDBE = database.NewErrorHandler(errs.ErrCryptoKeyNotFound)

func sameScope2(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func (s *oracleStore) fail(op string, t models.CryptoKeyType) bool {
	if s.failNext != op || (s.failType != "" && s.failType != t) {
		return false
	}
	s.failNext, s.failType = "", ""
	return true
}

func (s *oracleStore) rival() {
	if r := s.afterRead; r != nil {
		s.afterRead = nil
		r()
	}
}

func (s *oracleStore) active(t models.CryptoKeyType, p *uuid.UUID) []models.CryptoKey {
	var out []models.CryptoKey
	for _, r := range s.rows {
		if r.Type == t && r.Status == models.CryptoKeyStatusActive && sameScope2(r.ProjectID, p) {
			out = append(out, r)
		}
	}
	return out
}

func (s *oracleStore) GetActive(_ context.Context, t models.CryptoKeyType, p *uuid.UUID) (*models.CryptoKey, error) {
	if s.fail("GetActive", "") {
		return nil, keysDBE(errInjected)
	}
	a := s.active(t, p)
	s.rival()
	if len(a) == 0 {
		return nil, &database.NotFoundError{Named: errs.ErrCryptoKeyNotFound}
	}
	return &a[0], nil
}

func (s *oracleStore) GetByID(_ context.Context, id uuid.UUID) (*models.CryptoKey, error) {
	for _, r := range s.rows {
		if r.ID == id {
			return &r, nil
		}
	}
	return nil, &database.NotFoundError{Named: errs.ErrCryptoKeyNotFound}
}

func (s *oracleStore) GetActiveSigningKeys(_ context.Context, p *uuid.UUID) ([]models.ActiveSigningKey, error) {
	var out []models.ActiveSigningKey
	for _, r := range s.rows {
		if sameScope2(r.ProjectID, p) && r.Type == models.SigningCryptoKeyType &&
			(r.Status == models.CryptoKeyStatusActive || r.Status == models.CryptoKeyStatusRetiring) {
			out = append(out, models.ActiveSigningKey{ID: r.ID, PublicKey: r.PublicKey, Algorithm: r.Algorithm})
		}
	}
	return out, nil
}

func (s *oracleStore) Create(_ context.Context, p *uuid.UUID, pair *crypto.KeyPair, t string, exp *time.Time) (*models.CryptoKey, error) {
	kt := models.CryptoKeyType(t)
	if s.fail("Create", kt) {
		return nil, keysDBE(errInjected)
	}
	if len(s.active(kt, p)) > 0 {
		// What the real repo answers once boot registers the constraint.
		return nil, &database.ViolationError{
			Named: errs.ErrActiveCryptoKeyTaken, Class: database.ErrUniqueViolation,
			Err: &pgconn.PgError{Code: "23505", ConstraintName: "uniq_crypto_keys_active", Message: "duplicate key value"},
		}
	}
	r := models.CryptoKey{
		ID: uuid.New(), ProjectID: p, Type: kt, Status: models.CryptoKeyStatusActive,
		PublicKey: pair.Public, EncryptedPrivateKey: pair.EncryptedPrivate, Algorithm: pair.Algorithm,
		CreatedAt: s.now(), ExpiresAt: exp,
	}
	s.rows = append(s.rows, r)
	return &r, nil
}

func (s *oracleStore) Retire(_ context.Context, id uuid.UUID, at time.Time) (bool, error) {
	if s.fail("Retire", "") {
		return false, keysDBE(errInjected)
	}
	for i := range s.rows {
		if s.rows[i].ID == id && s.rows[i].Status == models.CryptoKeyStatusActive {
			s.rows[i].Status = models.CryptoKeyStatusRetiring
			s.rows[i].RotatedAt = &at
			return true, nil
		}
	}
	return false, nil
}

func (s *oracleStore) sweep(p *uuid.UUID, all bool, before time.Time) int64 {
	var n int64
	for i := range s.rows {
		r := &s.rows[i]
		if r.Status == models.CryptoKeyStatusRetiring && r.RotatedAt != nil && r.RotatedAt.Before(before) &&
			(all || sameScope2(r.ProjectID, p)) {
			r.Status = models.CryptoKeyStatusRetired
			n++
		}
	}
	return n
}

func (s *oracleStore) SweepRetiring(_ context.Context, p *uuid.UUID, before time.Time) (int64, error) {
	if s.fail("SweepRetiring", "") {
		return 0, keysDBE(errInjected)
	}
	return s.sweep(p, false, before), nil
}

func (s *oracleStore) ListActive(context.Context) ([]models.CryptoKey, error) {
	if s.fail("ListActive", "") {
		return nil, keysDBE(errInjected)
	}
	var out []models.CryptoKey
	for _, r := range s.rows {
		if r.Status == models.CryptoKeyStatusActive {
			out = append(out, r)
		}
	}
	s.rival()
	return out, nil
}

func (s *oracleStore) SweepAllRetiring(_ context.Context, before time.Time) (int64, error) {
	if s.fail("SweepAllRetiring", "") {
		return 0, keysDBE(errInjected)
	}
	return s.sweep(nil, true, before), nil
}

// oracleTx is a transaction over the store: a failed fn rolls the rows
// back. Like PgxTxRunner it refuses to nest.
type oracleTx struct{ s *oracleStore }

type txMark struct{}

func (x oracleTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	if ctx.Value(database.TxKeyValue) != nil {
		return errors.New("nested transactions not allowed")
	}
	// One database: the blacklist rolls back with the keys, as Rotate's
	// claims and an on-demand rotation share its transaction.
	snap, claimed := slices.Clone(x.s.rows), maps.Clone(x.s.blacklist.claimed)
	err := fn(context.WithValue(ctx, database.TxKeyValue, txMark{}))
	if err != nil {
		x.s.rows, x.s.blacklist.claimed = snap, claimed
	}
	return err
}

type oracleProjects struct {
	ports.ProjectRepo

	list []models.Project
}

func (p *oracleProjects) ListAll(context.Context) ([]models.Project, error) {
	return slices.Clone(p.list), nil
}

func (p *oracleProjects) GetByID(_ context.Context, id uuid.UUID) (*models.Project, error) {
	for _, x := range p.list {
		if x.ID == id {
			return &x, nil
		}
	}
	return nil, &database.NotFoundError{Named: errs.ErrProjectNotFound}
}

// oracleBlacklist is just enough of the blacklist for refreshes: Append
// claims a target once, and a claimed token target reads back as revoked.
type oracleBlacklist struct {
	ports.BlacklistRepo

	claimed map[string]bool
}

func (b *oracleBlacklist) Append(_ context.Context, e models.BlacklistEntry) (bool, error) {
	if b.claimed[e.Target] {
		return false, nil
	}
	b.claimed[e.Target] = true
	return true, nil
}

func (b *oracleBlacklist) ListActiveForVerify(_ context.Context, tokenTargets []string, _ string) ([]models.BlacklistEntry, error) {
	var out []models.BlacklistEntry
	for _, target := range tokenTargets {
		if b.claimed[target] {
			out = append(out, models.BlacklistEntry{Target: target, Type: models.BlacklistEntryTypeToken})
		}
	}
	return out, nil
}

type oracleActors struct {
	ports.ActorRepo

	h *keyHistory
}

func (a oracleActors) GetByID(_ context.Context, id uuid.UUID) (*models.Actor, error) {
	for _, x := range a.h.actors {
		if x.ID == id {
			return x, nil
		}
	}
	return nil, &database.NotFoundError{Named: errs.ErrActorNotFound}
}

var fixedEncryption = &crypto.KeyPair{Public: "enc-pub", EncryptedPrivate: "enc-priv", Algorithm: "RSA-OAEP"}

// ── Model and driver ─────────────────────────────────────────────────────

type minted struct {
	tok   string
	kind  string // "access" or "refresh"
	scope *uuid.UUID
	kid   uuid.UUID
	exp   time.Time
	pair  int // the Mint or Rotate that signed it
}

type keyHistory struct {
	now       time.Time
	store     *oracleStore
	projects  *oracleProjects
	keys      *Manager
	tok       *tokens.Manager
	scopes    []*uuid.UUID // nil is the platform
	actors    map[uuid.UUID]*models.Actor
	tokens    []minted
	revoked   map[uuid.UUID]bool
	announced int
	pairs     int // pairs signed so far
}

func newKeyHistory(t *rapid.T) *keyHistory {
	start := time.Now().Truncate(time.Second).Add(2 * time.Second)
	h := &keyHistory{now: start, revoked: map[uuid.UUID]bool{}, actors: map[uuid.UUID]*models.Actor{}}
	now := func() time.Time { return h.now }
	h.store = &oracleStore{now: now}
	h.projects = &oracleProjects{}
	gen := func(kt models.CryptoKeyType) (*crypto.KeyPair, error) {
		if kt == models.EncryptionCryptoKeyType {
			return fixedEncryption, nil
		}
		return okVault.GenerateKeyPair(string(kt))
	}
	h.keys = NewManager(h.store, h.projects, Config{KeyLifetime: okLifetime, RefreshTTL: okRefresh, RotateInterval: okRotate, Vault: okVault},
		WithClock(now), WithKeyGen(gen), WithTx(oracleTx{s: h.store}),
		WithOnChange(func(context.Context) {
			h.announced++
			if h.tok != nil {
				h.tok.InvalidateKeyCache()
			}
		}))
	// Wired as build.go wires it: Rotate runs in a transaction, so an
	// on-demand key rotation during a refresh runs inside it.
	h.store.blacklist = &oracleBlacklist{claimed: map[string]bool{}}
	h.tok = tokens.NewManager(h.store, h.store.blacklist, oracleActors{h: h}, h.projects,
		tokens.Config{Issuer: "idx-oracle", AccessTTL: okAccess, RefreshTTL: okRefresh, Vault: okVault},
		tokens.WithClock(now), tokens.WithKeys(h.keys), tokens.WithTx(oracleTx{s: h.store}))
	h.scopes = []*uuid.UUID{nil}
	// A legacy platform key with no expiry, sometimes: the old provisioning
	// path stamped NULL.
	if rapid.Bool().Draw(t, "legacyPlatformKey") {
		pair, err := gen(models.SigningCryptoKeyType)
		if err != nil {
			t.Fatalf("gen: %v", err)
		}
		h.store.rows = append(h.store.rows, models.CryptoKey{
			ID: uuid.New(), Type: models.SigningCryptoKeyType, Status: models.CryptoKeyStatusActive,
			PublicKey: pair.Public, EncryptedPrivateKey: pair.EncryptedPrivate, Algorithm: pair.Algorithm, CreatedAt: h.now,
		})
	}
	return h
}

var keyTypesAll = []models.CryptoKeyType{models.SigningCryptoKeyType, models.EncryptionCryptoKeyType}

type slot struct {
	scope uuid.UUID // uuid.Nil() for the platform
	typ   models.CryptoKeyType
}

func (h *keyHistory) activeSlots() map[slot]int {
	out := map[slot]int{}
	for _, r := range h.store.rows {
		if r.Status == models.CryptoKeyStatusActive {
			out[slot{scopeOf(r.ProjectID), r.Type}]++
		}
	}
	return out
}

func (h *keyHistory) snapshot() map[uuid.UUID]models.CryptoKeyStatus {
	out := make(map[uuid.UUID]models.CryptoKeyStatus, len(h.store.rows))
	for _, r := range h.store.rows {
		out[r.ID] = r.Status
	}
	return out
}

func changed(a, b map[uuid.UUID]models.CryptoKeyStatus) bool {
	if len(a) != len(b) {
		return true
	}
	for id, s := range a {
		if b[id] != s {
			return true
		}
	}
	return false
}

func (h *keyHistory) pickScope(t *rapid.T) *uuid.UUID {
	return h.scopes[rapid.IntRange(0, len(h.scopes)-1).Draw(t, "scope")]
}

func (h *keyHistory) actorFor(scope *uuid.UUID) *models.Actor {
	id := scopeOf(scope)
	if a, ok := h.actors[id]; ok {
		return a
	}
	email := "user@example.com"
	a := &models.Actor{ID: uuid.New(), Email: &email, Type: models.HumanActorType, ProjectID: scope}
	h.actors[id] = a
	return a
}

// injectFailure arms one write or read to fail during the next run.
func (h *keyHistory) injectFailure(t *rapid.T) {
	op := rapid.SampledFrom([]string{"", "", "", "Create", "Retire", "SweepRetiring", "SweepAllRetiring", "ListActive", "GetActive"}).Draw(t, "failure")
	h.store.failNext, h.store.failType = op, ""
	if op == "Create" && rapid.Bool().Draw(t, "failSigningOnly") {
		h.store.failType = models.SigningCryptoKeyType
	}
}

// start is EnsureAll as a boot runs it: startup's batch loads and sweeps, and
// Start does the rest. A batch that fails changes nothing.
func (h *keyHistory) start(ctx context.Context) error {
	projects, err := h.keys.projects.ListAll(ctx)
	if err != nil {
		return err
	}
	l := Loaded{}
	for _, p := range projects {
		l.Projects = append(l.Projects, p.ID)
	}
	l.Active, err = h.store.ListActive(ctx)
	if err != nil {
		return err
	}
	l.Swept, err = h.store.SweepAllRetiring(ctx, h.keys.SweepBefore())
	if err != nil {
		return err
	}
	return h.keys.Start(ctx, l)
}

// run calls Ensure (one scope) or EnsureAll and holds K1, K3 and K6 on it.
func (h *keyHistory) run(t *rapid.T, scope *uuid.UUID, all bool) error {
	return h.runIn(t, scope, all, false)
}

// runIn is run, optionally inside a caller's transaction (project creation
// provisions its keys inside its own).
func (h *keyHistory) runIn(t *rapid.T, scope *uuid.UUID, all, inCallerTx bool) error {
	before, had := h.snapshot(), h.activeSlots()
	announced := h.announced
	armed := h.store.failNext
	var err error
	switch {
	case all && rapid.Bool().Draw(t, "atStartup"):
		err = h.start(context.Background())
	case all:
		err = h.keys.EnsureAll(context.Background())
	case inCallerTx:
		err = oracleTx{s: h.store}.WithinTx(context.Background(), func(ctx context.Context) error {
			return h.keys.Ensure(ctx, scope)
		})
	default:
		err = h.keys.Ensure(context.Background(), scope)
	}
	h.store.failNext, h.store.failType = "", ""
	if armed == "" && err != nil {
		// The package doc: safe to run on every boot and every tick.
		t.Fatalf("K3: a run with no failure injected failed (in a caller's transaction: %v): %v", inCallerTx, err)
	}

	after := h.activeSlots()
	for s, n := range had {
		if n > 0 && after[s] == 0 {
			t.Fatalf("K1: scope %v lost its only active %s key (run err %v)", s.scope, s.typ, err)
		}
	}
	if err != nil {
		return err
	}
	h.checkSucceeded(t, scope, all, before, announced)
	return nil
}

// checkSucceeded holds K3 and K6 on a run that succeeded.
func (h *keyHistory) checkSucceeded(t *rapid.T, scope *uuid.UUID, all bool, before map[uuid.UUID]models.CryptoKeyStatus, announced int) {
	covered := []*uuid.UUID{scope}
	if all {
		covered = h.scopes
	}
	for _, sc := range covered {
		for _, kt := range keyTypesAll {
			a := h.store.active(kt, sc)
			if len(a) != 1 {
				t.Fatalf("K3: after a successful run, scope %v has %d active %s keys, want 1", scopeOf(sc), len(a), kt)
			}
			if a[0].ExpiresAt == nil || a[0].ExpiresAt.Sub(h.now) <= okRotate {
				t.Fatalf("K3: after a successful run, scope %v's active %s key has expiry %v, want more than %v after %v", scopeOf(sc), kt, a[0].ExpiresAt, okRotate, h.now)
			}
		}
	}
	for _, r := range h.store.rows {
		if r.Status == models.CryptoKeyStatusRetiring && r.RotatedAt.Before(h.now.Add(-okRefresh)) &&
			(all || sameScope2(r.ProjectID, scope)) {
			t.Fatalf("K3: retiring key %v (rotated %v) is past its grace after a successful run", r.ID, r.RotatedAt)
		}
	}
	if did := changed(before, h.snapshot()); did != (h.announced > announced) {
		t.Fatalf("K6: run changed keys %v, but onChange fired %d times", did, h.announced-announced)
	}
}

// ── Actions ──────────────────────────────────────────────────────────────

func (h *keyHistory) tick(t *rapid.T) {
	h.injectFailure(t)
	_ = h.run(t, nil, true)
}

func (h *keyHistory) ensure(t *rapid.T) {
	scope := h.pickScope(t)
	h.injectFailure(t)
	err := h.run(t, scope, false)
	if err != nil {
		return
	}
	// K6: a second run at the same instant changes nothing.
	before, announced := h.snapshot(), h.announced
	err = h.keys.Ensure(context.Background(), scope)
	if err != nil || changed(before, h.snapshot()) || h.announced != announced {
		t.Fatalf("K6: a second Ensure at the same instant: err %v, changed %v, announced %d", err, changed(before, h.snapshot()), h.announced-announced)
	}
}

// newProject adds a project; usually its creation provisions its keys, but
// sometimes they are left to the worker (an older project, or a run that
// failed).
func (h *keyHistory) newProject(t *rapid.T) {
	if len(h.scopes) >= 4 {
		t.Skip("enough projects")
	}
	id := uuid.New()
	h.projects.list = append(h.projects.list, models.Project{ID: id})
	h.scopes = append(h.scopes, &id)
	if rapid.Bool().Draw(t, "provisionNow") {
		// Like the projects feature: create and provision in one
		// transaction, so a failed provisioning rolls the project back.
		h.injectFailure(t)
		err := h.runIn(t, &id, false, true)
		if err != nil {
			h.projects.list = h.projects.list[:len(h.projects.list)-1]
			h.scopes = h.scopes[:len(h.scopes)-1]
		}
	}
}

// race runs one run while a rival run lands right after its first read.
func (h *keyHistory) race(t *rapid.T) {
	scope := h.pickScope(t)
	outerAll := rapid.Bool().Draw(t, "outerAll")
	rivalAll := rapid.Bool().Draw(t, "rivalAll")
	var rivalErr error
	h.store.afterRead = func() {
		if rivalAll {
			rivalErr = h.keys.EnsureAll(context.Background())
		} else {
			rivalErr = h.keys.Ensure(context.Background(), scope)
		}
	}
	var err error
	if outerAll {
		err = h.keys.EnsureAll(context.Background())
	} else {
		err = h.keys.Ensure(context.Background(), scope)
	}
	h.store.afterRead = nil
	if err != nil || rivalErr != nil {
		t.Fatalf("K2: overlapping runs (outer all %v, rival all %v): outer err %v, rival err %v; the loser must succeed as if it had made the key", outerAll, rivalAll, err, rivalErr)
	}
}

func (h *keyHistory) step(t *rapid.T) {
	var d time.Duration
	switch rapid.IntRange(0, 5).Draw(t, "stepKind") {
	case 0:
		d = time.Duration(rapid.IntRange(1, 59).Draw(t, "min")) * time.Minute
	case 1:
		d = okRotate + time.Duration(rapid.IntRange(-2000, 2000).Draw(t, "rotateEdgeMs"))*time.Millisecond
	case 2:
		d = time.Duration(rapid.IntRange(1, 30).Draw(t, "h")) * time.Hour
	case 3:
		d = okRefresh + time.Duration(rapid.IntRange(-2000, 2000).Draw(t, "refreshEdgeMs"))*time.Millisecond
	case 4:
		d = okLifetime - okRotate + time.Duration(rapid.IntRange(-2000, 2000).Draw(t, "leadEdgeMs"))*time.Millisecond
	default:
		d = okLifetime + time.Duration(rapid.IntRange(0, 72).Draw(t, "pastExpiryH"))*time.Hour
	}
	h.now = h.now.Add(d)
}

// mint logs a user in (K8).
func (h *keyHistory) mint(t *rapid.T) {
	h.mintFor(t, h.pickScope(t))
}

func (h *keyHistory) mintFor(t *rapid.T, scope *uuid.UUID) {
	h.sign(t, scope, "Mint", func() (*models.UserTokensOutput, error) {
		return h.tok.Mint(context.Background(), h.actorFor(scope))
	}, -1)
}

// refresh redeems a live refresh token. Rotate runs in a transaction, so
// when the scope's key has expired, the on-demand rotation runs inside it
// (K8, K1).
func (h *keyHistory) refresh(t *rapid.T) {
	var live []minted
	for _, m := range h.tokens {
		if m.kind == "refresh" && h.now.Before(m.exp) && !h.revoked[m.kid] {
			live = append(live, m)
		}
	}
	if len(live) == 0 {
		t.Skip("no live refresh token")
	}
	m := rapid.SampledFrom(live).Draw(t, "refreshToken")
	h.sign(t, m.scope, "Rotate", func() (*models.UserTokensOutput, error) {
		_, out, err := h.tok.Rotate(context.Background(), m.tok)
		return out, err
	}, m.pair)
}

// refreshAcrossExpiry is a constructed history: a login an hour before the
// scope's signing key expires, no worker run, then a refresh just after it
// expired, so the on-demand rotation runs inside Rotate's transaction.
func (h *keyHistory) refreshAcrossExpiry(t *rapid.T) {
	scope := h.pickScope(t)
	active := h.store.active(models.SigningCryptoKeyType, scope)
	if len(active) != 1 || active[0].ExpiresAt == nil || !h.now.Before(active[0].ExpiresAt.Add(-time.Hour)) {
		t.Skip("no key an hour or more from expiry")
	}
	h.now = active[0].ExpiresAt.Add(-time.Hour)
	h.mintFor(t, scope)
	h.now = active[0].ExpiresAt.Add(time.Duration(rapid.IntRange(0, 3600).Draw(t, "pastExpiryS")) * time.Second)
	m := h.tokens[len(h.tokens)-1]
	h.sign(t, scope, "Rotate", func() (*models.UserTokensOutput, error) {
		_, out, err := h.tok.Rotate(context.Background(), m.tok)
		return out, err
	}, m.pair)
}

// sign runs a call that signs a fresh pair for scope (Mint, or Rotate of
// pair consumes) and holds K8 on it: never with an expired key; when the
// on-demand rotation fails, nothing is signed and the old key stays.
func (h *keyHistory) sign(t *rapid.T, scope *uuid.UUID, what string, call func() (*models.UserTokensOutput, error), consumes int) {
	active := h.store.active(models.SigningCryptoKeyType, scope)
	expired := len(active) == 1 && active[0].ExpiresAt != nil && !h.now.Before(*active[0].ExpiresAt)
	failRotation := expired && rapid.IntRange(0, 3).Draw(t, "failOnDemand") == 0
	if failRotation {
		h.store.failNext, h.store.failType = "Create", models.SigningCryptoKeyType
	}
	out, err := call()
	h.store.failNext, h.store.failType = "", ""

	switch {
	case len(active) == 0:
		if err == nil {
			t.Fatalf("limit: %s with no active key signed a token", what)
		}
		return
	case failRotation:
		if err == nil {
			t.Fatalf("K8: %s signed although its key expired and the rotation failed", what)
		}
		if a := h.store.active(models.SigningCryptoKeyType, scope); len(a) != 1 || a[0].ID != active[0].ID {
			t.Fatalf("K1: a failed on-demand rotation left %d active keys", len(a))
		}
		return
	case err != nil:
		t.Fatalf("K8: %s = %v (key expired %v)", what, err, expired)
	}
	kid := kidOf(t, out.AccessToken)
	if expired && kid == active[0].ID {
		t.Fatalf("K8: %s signed with key %v, which expired at %v (now %v)", what, kid, active[0].ExpiresAt, h.now)
	}
	if !expired && kid != active[0].ID {
		t.Fatalf("K8: %s signed with %v, want the active key %v", what, kid, active[0].ID)
	}
	if consumes >= 0 { // the redeemed pair is revoked now
		h.tokens = slices.DeleteFunc(h.tokens, func(m minted) bool { return m.pair == consumes })
	}
	h.pairs++
	h.tokens = append(h.tokens,
		minted{tok: out.AccessToken, kind: "access", scope: scope, kid: kid, exp: h.now.Truncate(time.Second).Add(okAccess), pair: h.pairs},
		minted{tok: out.RefreshToken, kind: "refresh", scope: scope, kid: kid, exp: h.now.Truncate(time.Second).Add(okRefresh), pair: h.pairs})
}

// revoke is an operator killing a retiring signing key by hand.
func (h *keyHistory) revoke(t *rapid.T) {
	var ids []int
	for i, r := range h.store.rows {
		if r.Type == models.SigningCryptoKeyType && r.Status == models.CryptoKeyStatusRetiring {
			ids = append(ids, i)
		}
	}
	if len(ids) == 0 {
		t.Skip("no retiring key")
	}
	i := rapid.SampledFrom(ids).Draw(t, "revokeKey")
	h.store.rows[i].Status = models.CryptoKeyStatusRevoked
	h.revoked[h.store.rows[i].ID] = true
	// An out-of-band operator revocation bypasses keys.Manager, so the
	// operator also clears the in-process key cache (or restarts the container).
	h.tok.InvalidateKeyCache()
}

// forge signs a fresh token with a key reference that is wrong in one way
// (K7).
func (h *keyHistory) forge(t *rapid.T) {
	scope := h.pickScope(t)
	var retired, revoked []models.CryptoKey
	for _, r := range h.store.rows {
		if r.Type != models.SigningCryptoKeyType || !sameScope2(r.ProjectID, scope) {
			continue
		}
		switch r.Status {
		case models.CryptoKeyStatusRetired:
			retired = append(retired, r)
		case models.CryptoKeyStatusRevoked:
			revoked = append(revoked, r)
		}
	}
	defects := []string{"missing key", "not a uuid", "empty kid", "no kid"}
	if len(retired) > 0 {
		defects = append(defects, "retired key")
	}
	if len(revoked) > 0 {
		defects = append(defects, "revoked key")
	}
	defect := rapid.SampledFrom(defects).Draw(t, "defect")

	pair, err := okVault.GenerateKeyPair("signing")
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	var kid any
	var want error
	switch defect {
	case "missing key":
		kid, want = uuid.New().String(), errs.ErrOutdatedToken
	case "not a uuid":
		kid, want = "key-1", errs.ErrInvalidKID
	case "empty kid":
		kid, want = "", errs.ErrMissingKID
	case "no kid":
		want = errs.ErrMissingKID
	case "retired key":
		k := rapid.SampledFrom(retired).Draw(t, "retiredKey")
		kid, want, pair = k.ID.String(), errs.ErrSigningKeyRetired, k.ToKeyPair()
	case "revoked key":
		k := rapid.SampledFrom(revoked).Draw(t, "revokedKey")
		kid, want, pair = k.ID.String(), errs.ErrSigningKeyRevoked, k.ToKeyPair()
	}
	a := h.actorFor(scope)
	claims := models.AccessClaims{
		Sub:       models.AccessSub{ID: a.ID, ProjectID: scope, Email: a.Email, Type: a.Type},
		ExpiresAt: jwt.NewNumericDate(h.now.Add(okAccess)), IssuedAt: jwt.NewNumericDate(h.now),
		Issuer: "idx-oracle", ID: uuid.New().String(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	if kid != nil {
		token.Header["kid"] = kid
	}
	payload, err := token.SigningString()
	if err != nil {
		t.Fatalf("forge: %v", err)
	}
	signed, err := okVault.SignToken([]byte(payload), pair)
	if err != nil {
		t.Fatalf("forge: %v", err)
	}
	err = h.tok.Verify(context.Background(), signed, &models.AccessClaims{})
	if !errors.Is(err, want) {
		t.Fatalf("K7: a token with %s: Verify = %v, want %v", defect, err, want)
	}
}

func kidOf(t *rapid.T, tok string) uuid.UUID {
	c := &models.AccessClaims{}
	parsed, err := crypto.OpenUnverified(tok, c)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	s, _ := parsed.Header["kid"].(string)
	id, err := uuid.Parse(s)
	if err != nil {
		t.Fatalf("kid %q: %v", s, err)
	}
	return id
}

// check runs after every step: K2, K4 and K5.
func (h *keyHistory) check(t *rapid.T) {
	h.checkKeys(t)
	h.checkTokens(t, h.checkJWKS(t))
}

func (h *keyHistory) checkKeys(t *rapid.T) {
	for s, n := range h.activeSlots() {
		if n > 1 {
			t.Fatalf("K2: scope %v has %d active %s keys", s.scope, n, s.typ)
		}
	}
	for _, r := range h.store.rows {
		if r.Status == models.CryptoKeyStatusRetired && (r.RotatedAt == nil || !r.RotatedAt.Before(h.now.Add(-okRefresh))) {
			t.Fatalf("K4: key %v retired at %v, before rotated_at %v + %v", r.ID, h.now, r.RotatedAt, okRefresh)
		}
	}
}

// checkJWKS holds K5's "never a retired or revoked key" and returns each
// scope's published kids.
func (h *keyHistory) checkJWKS(t *rapid.T) map[uuid.UUID]map[string]bool {
	jwks := map[uuid.UUID]map[string]bool{}
	for _, sc := range h.scopes {
		doc, err := h.tok.JWKS(context.Background(), sc)
		if err != nil {
			t.Fatalf("K5: JWKS(%v) = %v", scopeOf(sc), err)
		}
		ids := map[string]bool{}
		for _, k := range doc {
			kid, _ := k["kid"].(string)
			ids[kid] = true
		}
		jwks[scopeOf(sc)] = ids
	}
	for _, r := range h.store.rows {
		if r.Status == models.CryptoKeyStatusRetired || r.Status == models.CryptoKeyStatusRevoked {
			if jwks[scopeOf(r.ProjectID)][r.ID.String()] {
				t.Fatalf("K5: JWKS lists %s key %v", r.Status, r.ID)
			}
		}
	}
	return jwks
}

// checkTokens holds K4 and K5 on every token Mint signed.
func (h *keyHistory) checkTokens(t *rapid.T, jwks map[uuid.UUID]map[string]bool) {
	for _, m := range h.tokens {
		var claims jwt.Claims = &models.AccessClaims{}
		if m.kind == "refresh" {
			claims = &models.RefreshClaims{}
		}
		err := h.tok.Verify(context.Background(), m.tok, claims)
		switch {
		case !h.now.Before(m.exp):
			if !errors.Is(err, errs.ErrTokenExpired) {
				t.Fatalf("K4: an expired %s token: Verify = %v, want expired", m.kind, err)
			}
		case h.revoked[m.kid]:
			if !errors.Is(err, errs.ErrSigningKeyRevoked) {
				t.Fatalf("K7: a %s token whose key an operator revoked: Verify = %v", m.kind, err)
			}
		default:
			if err != nil {
				t.Fatalf("K4: a live %s token (key %v, expires %v, now %v): Verify = %v", m.kind, m.kid, m.exp, h.now, err)
			}
			if !jwks[scopeOf(m.scope)][m.kid.String()] {
				k, _ := h.store.GetByID(context.Background(), m.kid)
				t.Fatalf("K5: JWKS(%v) does not list key %v (scope %v, status %s) of a live %s token", scopeOf(m.scope), m.kid, scopeOf(k.ProjectID), k.Status, m.kind)
			}
		}
	}
}

func TestKeyLifecycleOracle(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		h := newKeyHistory(t)
		t.Repeat(map[string]func(*rapid.T){
			"tick":                h.tick,
			"ensure":              h.ensure,
			"newProject":          h.newProject,
			"race":                h.race,
			"step":                h.step,
			"mint":                h.mint,
			"revoke":              h.revoke,
			"forge":               h.forge,
			"refresh":             h.refresh,
			"refreshAcrossExpiry": h.refreshAcrossExpiry,
			"":                    h.check,
		})
	})
}
