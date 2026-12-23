package tokens

// Oracle: the token session lifecycle.
//
// Owns Mint, Verify, Rotate, Revoke and EndSessions on Manager: everything
// that decides whether a token works. It generates long sequences of those
// calls across two actors (one platform actor, one in a project with a
// verified domain), with clock steps from milliseconds to past a refresh
// lifetime and injected database failures. After every step it asks the
// real Manager about every token ever issued, and compares each answer
// with a model that computes the expected answer the simple way.
//
// Laws (approved by Sophia Hoffmann, MintzyG, 2026-12-08):
//
//  L1 Liveness. For every sequence of calls, Verify accepts a token exactly
//     when it is live: minted, not past its expiry, not revoked by a
//     rotation or a logout, and not ended by a reset.
//     Authority: the Verify doc comment (manager.go, "Verify opens tokenStr").
//
//  L2 The right refusal. For every dead token, Verify says why: expired is
//     ErrTokenExpired, revoked or ended is ErrTokenRevoked, the wrong kind is
//     ErrInvalidToken. Expiry is checked first.
//     Authority: Verify's "Expiry first" comment.
//
//  L3 Kinds do not mix. For every token, an access token never verifies as
//     a refresh token, nor the other way round.
//     Authority: the kindProbe comment.
//
//  L4 Rotation is single-use. For every live refresh token, the first Rotate
//     returns a fresh live pair for the same actor and kills the old pair;
//     every later Rotate of it is ErrTokenRevoked.
//     Authority: the Rotate doc comment.
//
//  L5 Logout ends the session. For every Revoke of a session's access token,
//     that access token and the refresh token minted with it are dead
//     afterwards, for the refresh token's whole lifetime. Logout takes only
//     the access token.
//     Authority: decision, Sophia Hoffmann (MintzyG), 2026-12-08, after a
//     probe showed a logout with an empty, garbage or other session's
//     refresh token leaving the session's refresh token able to rotate.
//
//  L6 A reset ends everything in its second. For every EndSessions(actor)
//     at time c, every token of that actor issued at or before c's second
//     (iat <= floor(c)) is dead, including a login later in that same
//     second; tokens issued in later seconds work. Calling it again moves
//     the cutoff.
//     Authority: decision, Sophia Hoffmann (MintzyG), 2026-12-08, after a
//     probe showed a session minted earlier in the reset's second surviving
//     and rotating forever.
//
//  L7 Rotate fails closed. For every failure inside Rotate (either blacklist
//     write, or the actor read), Rotate returns an error, mints nothing, and
//     leaves the old pair as it was, so a retry works.
//     Authority: the Rotate doc comment ("the old pair survives"), and
//     decision, Sophia Hoffmann (MintzyG), 2026-12-08, to make the code
//     match it.
//
//  L8 Mint states the truth. For every actor and time, Mint returns a pair
//     whose access token names the actor, carries the project id (or the
//     issuer, for a platform actor) as audience and the project's verified
//     domain, and whose stated expiries are now+AccessTTL and now+RefreshTTL.
//     Authority: the Mint doc comment and the audience doc comment.
//
//  L9 No panic on any input. For every string, Verify and Rotate return an
//     error, never panic, and change nothing.
//     Authority: these take raw request headers.
//
//  L10 Verify fails closed, quietly. For every database read that fails
//     inside Verify (the token's blacklist entry, its session's, the actor's
//     reset cutoff, or the signing key), Verify refuses the token, and the
//     API answers a generic 500 Internal Server Error that does not carry
//     the database's message.
//     Authority: decision, Sophia Hoffmann (MintzyG), 2026-12-08.
//
//  L11 Malformed tokens are refused. For every token signed with
//     IdentityX's own key but missing iat, exp or jti, or with a kid that is
//     missing, empty or not a string, Verify and Rotate refuse it and Revoke
//     returns an error, none of them panics, and no session changes.
//     Authority: decision, Sophia Hoffmann (MintzyG), 2026-12-08 ("refuse
//     them, maximum security here").
//
//  L12 No signing with an expired key. Once the signing key is past its
//     expires_at, and no key lifecycle is wired to rotate it, Mint signs
//     nothing and Rotate fails with the old pair intact; tokens already
//     signed keep verifying until they expire.
//     Authority: decision, Sophia Hoffmann (MintzyG), 2026-12-08 (key
//     rotation finding 3: "this should be loud failure"). The key oracle
//     (internal/keys) holds the rotate-on-demand half.
//
// Model. A table of sessions (actor, issued-at second, revoked) and one
// reset cutoff per actor, under one clock. A rotation or a logout marks the
// session revoked; a reset sets the cutoff. Expiry is the issued-at second
// plus the TTL, because JWT times hold whole seconds.
//
// Limits (what this oracle does not check, and why):
//   - One active signing key signs everything: retiring, retired, revoked
//     and missing keys belong with the key-rotation oracle.
//   - JWKS publishing is not lifecycle.
//   - The fake database shares the app clock, so skew between Postgres
//     NOW() and the app clock is not modelled.
//   - Revoke trusts its access token: the auth middleware verifies the
//     bearer before logout runs, so Revoke is only given tokens Mint made.
//   - Races are modelled at one point only: a second rotation, or a
//     logout, landing between a Rotate's Verify and its writes. The fake
//     blacklist is single-threaded; the unique index does the real work.

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/app/errmap"
	"IdentityX/internal/problems"
	"IdentityX/models"
	"IdentityX/ports"
	"lib/crypto"

	"github.com/TrieOH/ts/kit/database"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"pgregory.net/rapid"
)

const (
	oracleIssuer     = "idx-oracle"
	oracleAccessTTL  = 15 * time.Minute
	oracleRefreshTTL = 24 * time.Hour
)

// ── Fake database ────────────────────────────────────────────────────────

// oracleBlacklist behaves like the blacklist SQL: unique (type, target,
// project), Append is ON CONFLICT DO NOTHING, Put restarts created_at, and
// reads skip expired entries. failAppend fails the append with that number;
// failPut fails the next Put.
type oracleBlacklist struct {
	ports.BlacklistRepo

	now        func() time.Time
	entries    map[string]models.BlacklistEntry
	appends    int
	failAppend int
	failPut    bool
	// afterActorRead, when set, runs once right after the next actor-entry
	// read: the last read Verify makes, so it lands between a Rotate's
	// Verify and its writes.
	afterActorRead func()
	// failRead, when above zero, fails the read with that number from now
	// with readErr, through the real repo's error handler; readFired
	// reports that it did.
	failRead  int
	readErr   error
	readFired bool
}

// blacklistDBE is the real blacklist repo's error handler.
var blacklistDBE = database.NewErrorHandler(errs.ErrBlacklistEntryNotFound)

var errInjected = errors.New("injected database failure")

func blKey(t models.BlacklistEntryType, target string, p *uuid.UUID) string {
	ps := "-"
	if p != nil {
		ps = p.String()
	}
	return string(t) + "|" + target + "|" + ps
}

func (b *oracleBlacklist) Append(_ context.Context, e models.BlacklistEntry) (bool, error) {
	b.appends++
	if b.appends == b.failAppend {
		return false, errInjected
	}
	k := blKey(e.Type, e.Target, e.ProjectID)
	if _, ok := b.entries[k]; ok {
		return false, nil
	}
	e.CreatedAt = b.now()
	b.entries[k] = e
	return true, nil
}

func (b *oracleBlacklist) Put(_ context.Context, e models.BlacklistEntry) error {
	if b.failPut {
		b.failPut = false
		return errInjected
	}
	e.CreatedAt = b.now()
	b.entries[blKey(e.Type, e.Target, e.ProjectID)] = e
	return nil
}

func (b *oracleBlacklist) ListActiveForVerify(_ context.Context, tokenTargets []string, actorTarget string) ([]models.BlacklistEntry, error) {
	if b.failRead > 0 {
		b.failRead--
		if b.failRead == 0 {
			b.readFired = true
			return nil, blacklistDBE(b.readErr)
		}
	}
	var found []models.BlacklistEntry
	for _, e := range b.entries {
		if e.ExpiresAt != nil && !e.ExpiresAt.After(b.now()) {
			continue
		}
		if e.Type == models.BlacklistEntryTypeActor && e.Target == actorTarget {
			found = append(found, e)
		} else if e.Type == models.BlacklistEntryTypeToken && slices.Contains(tokenTargets, e.Target) {
			found = append(found, e)
		}
	}
	// Another request lands right after this read: Verify's answer is
	// already stale when the caller acts on it.
	if b.afterActorRead != nil {
		race := b.afterActorRead
		b.afterActorRead = nil
		race()
	}
	return found, nil
}

// oracleTx is a transaction over the fake blacklist: a failed fn rolls the
// entries back.
type oracleTx struct{ bl *oracleBlacklist }

func (x oracleTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	snap := maps.Clone(x.bl.entries)
	err := fn(ctx)
	if err != nil {
		x.bl.entries = snap
	}
	return err
}

type oracleKeys struct {
	ports.CryptoKeysRepo

	key models.CryptoKey
	// failRead fails the next GetByID with readErr; readFired reports it.
	failRead  bool
	readErr   error
	readFired bool
}

func (k *oracleKeys) GetActive(context.Context, models.CryptoKeyType, *uuid.UUID) (*models.CryptoKey, error) {
	return &k.key, nil
}

func (k *oracleKeys) GetByID(_ context.Context, id uuid.UUID) (*models.CryptoKey, error) {
	if k.failRead {
		k.failRead, k.readFired = false, true
		return nil, database.NewErrorHandler(errs.ErrCryptoKeyNotFound)(k.readErr)
	}
	if id == k.key.ID {
		return &k.key, nil
	}
	return nil, database.ErrNotFound
}

type oracleActors struct {
	ports.ActorRepo

	byID map[uuid.UUID]*models.Actor
	fail bool
}

func (a *oracleActors) GetByID(_ context.Context, id uuid.UUID) (*models.Actor, error) {
	if a.fail {
		a.fail = false
		return nil, errInjected
	}
	if x, ok := a.byID[id]; ok {
		return x, nil
	}
	return nil, database.ErrNotFound
}

type oracleProjects struct {
	ports.ProjectRepo

	project models.Project
}

func (p *oracleProjects) GetByID(_ context.Context, id uuid.UUID) (*models.Project, error) {
	if id == p.project.ID {
		return &p.project, nil
	}
	return nil, database.ErrNotFound
}

// ── Model ────────────────────────────────────────────────────────────────

type tokenKind int

const (
	accessKind tokenKind = iota
	refreshKind
)

func (k tokenKind) String() string { return [...]string{"access", "refresh"}[k] }

// verdict is the model's expected answer to one Verify.
type verdict int

const (
	live verdict = iota
	expired
	revoked
	invalid
)

func (v verdict) String() string { return [...]string{"live", "expired", "revoked", "invalid"}[v] }

type session struct {
	actor   int
	iat     time.Time // whole seconds, as the JWT holds it
	access  string
	refresh string
	revoked bool // by a rotation or a logout
}

type model struct {
	now        time.Time
	sessions   []*session
	cutoffs    map[int]time.Time // actor → last EndSessions time
	keyExpires time.Time         // the signing key's expires_at
}

// keyExpired: the signing key is past its lifetime, and this oracle wires
// no key lifecycle to rotate it.
func (m *model) keyExpired() bool { return !m.now.Before(m.keyExpires) }

func (m *model) ttl(k tokenKind) time.Duration {
	if k == accessKind {
		return oracleAccessTTL
	}
	return oracleRefreshTTL
}

// expect is the model's answer to Verify(token of kind k, as kind as).
func (m *model) expect(s *session, k, as tokenKind) verdict {
	if !m.now.Before(s.iat.Add(m.ttl(k))) {
		return expired
	}
	if k != as {
		return invalid
	}
	if s.revoked {
		return revoked
	}
	if c, ok := m.cutoffs[s.actor]; ok && !s.iat.After(c.Truncate(time.Second)) {
		return revoked
	}
	return live
}

func matches(err error, v verdict) bool {
	switch v {
	case live:
		return err == nil
	case expired:
		return errors.Is(err, errs.ErrTokenExpired)
	case revoked:
		return errors.Is(err, errs.ErrTokenRevoked)
	default:
		return errors.Is(err, errs.ErrInvalidToken)
	}
}

// ── Driver ───────────────────────────────────────────────────────────────

type driver struct {
	mgr      *Manager
	bl       *oracleBlacklist
	keys     *oracleKeys
	kp       *crypto.KeyPair // signs malformed tokens with the real key
	actorsDB *oracleActors
	actors   [2]*models.Actor
	project  models.Project
	clock    *time.Time
}

func newDriver(t *rapid.T, clock *time.Time) *driver {
	kp, err := testVault.GenerateKeyPair("signing")
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}
	domain := new("app.example.com")
	verifiedAt := new(*clock)
	project := models.Project{ID: uuid.New(), Domain: domain, DomainVerifiedAt: verifiedAt}
	alice, bob := new("alice@example.com"), new("bob@example.com")
	d := &driver{project: project, clock: clock}
	d.actors[0] = &models.Actor{ID: uuid.New(), Email: alice, Type: models.HumanActorType}
	d.actors[1] = &models.Actor{ID: uuid.New(), Email: bob, Type: models.HumanActorType, ProjectID: &project.ID}
	d.actorsDB = &oracleActors{byID: map[uuid.UUID]*models.Actor{d.actors[0].ID: d.actors[0], d.actors[1].ID: d.actors[1]}}
	now := func() time.Time { return *clock }
	d.bl = &oracleBlacklist{now: now, entries: map[string]models.BlacklistEntry{}}
	keys := &oracleKeys{key: models.CryptoKey{
		ID: uuid.New(), Type: models.SigningCryptoKeyType, Status: models.CryptoKeyStatusActive,
		PublicKey: kp.Public, EncryptedPrivateKey: kp.EncryptedPrivate, Algorithm: kp.Algorithm,
	}}
	d.keys, d.kp = keys, kp
	d.mgr = NewManager(keys, d.bl, d.actorsDB, &oracleProjects{project: project}, Config{
		Issuer: oracleIssuer, AccessTTL: oracleAccessTTL, RefreshTTL: oracleRefreshTTL, Vault: testVault,
	}, WithClock(now), WithTx(oracleTx{bl: d.bl}))
	return d
}

func (d *driver) verify(tok string, as tokenKind) error {
	if as == accessKind {
		return d.mgr.Verify(context.Background(), tok, &models.AccessClaims{})
	}
	return d.mgr.Verify(context.Background(), tok, &models.RefreshClaims{})
}

func (d *driver) logout(access string) error {
	return d.mgr.Revoke(context.Background(), access)
}

// ── Histories and check ──────────────────────────────────────────────────

// clockStep draws a step that lands near the edges that matter: within a
// second (the reset cutoff), around the access lifetime, and around the
// refresh lifetime.
func clockStep(t *rapid.T) time.Duration {
	switch rapid.IntRange(0, 5).Draw(t, "stepKind") {
	case 0:
		return 0
	case 1:
		return time.Duration(rapid.IntRange(1, 999).Draw(t, "ms")) * time.Millisecond
	case 2:
		return time.Duration(rapid.IntRange(1, 120).Draw(t, "s")) * time.Second
	case 3:
		return oracleAccessTTL + time.Duration(rapid.IntRange(-2000, 2000).Draw(t, "accessEdgeMs"))*time.Millisecond
	case 4:
		return oracleRefreshTTL + time.Duration(rapid.IntRange(-2000, 2000).Draw(t, "refreshEdgeMs"))*time.Millisecond
	default:
		return time.Duration(rapid.IntRange(1, 6).Draw(t, "h")) * time.Hour
	}
}

// garbage draws a string that is not a token Mint made: random text, or a
// real token cut short or with one character changed.
func garbage(t *rapid.T, tokens []string) string {
	if len(tokens) == 0 || rapid.Bool().Draw(t, "random") {
		return rapid.String().Draw(t, "text")
	}
	tok := rapid.SampledFrom(tokens).Draw(t, "base")
	if rapid.Bool().Draw(t, "cut") {
		return tok[:rapid.IntRange(0, len(tok)-1).Draw(t, "cutAt")]
	}
	// Flip the top bit of one base64url character: a low-bit flip in a
	// segment's last character can land on padding bits and decode to the
	// same bytes, which would still be the real token.
	i := rapid.IntRange(0, len(tok)-1).Draw(t, "flipAt")
	v := strings.IndexByte(b64url, tok[i])
	if v < 0 {
		return tok[:i] + "x" + tok[i+1:] // a '.' separator
	}
	return tok[:i] + string(b64url[v^32]) + tok[i+1:]
}

const b64url = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"

func TestTokenLifecycleOracle(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Start ahead of the wall clock: the JWT library checks expiry
		// against it, and the model clock only moves forward from here.
		start := time.Now().Truncate(time.Second).Add(2*time.Second +
			time.Duration(rapid.IntRange(0, 999).Draw(t, "startMs"))*time.Millisecond)
		h := &history{m: &model{now: start, cutoffs: map[int]time.Time{}}}
		h.d = newDriver(t, &h.m.now)
		// The signing key's lifetime ends somewhere in the history; with no
		// key lifecycle wired, nothing rotates it (L12).
		h.m.keyExpires = start.Add(time.Duration(rapid.IntRange(1, 96).Draw(t, "keyLifeH")) * time.Hour)
		h.d.keys.key.ExpiresAt = &h.m.keyExpires

		t.Repeat(map[string]func(*rapid.T){
			"mint":      h.mint,
			"step":      h.step,
			"rotate":    h.rotate,
			"logout":    h.logout,
			"reset":     h.reset,
			"garbage":   h.garbage,
			"race":      h.race,
			"readFault": h.readFault,
			"malformed": h.malformed,
			"":          h.check,
		})
	})
}

// history is one generated sequence of calls: the model and the driver
// side by side. Each action calls the real Manager and updates the model.
type history struct {
	m *model
	d *driver
}

func (h *history) pick(t *rapid.T) *session {
	if len(h.m.sessions) == 0 {
		t.Skip("no session yet")
	}
	return h.m.sessions[rapid.IntRange(0, len(h.m.sessions)-1).Draw(t, "session")]
}

func (h *history) record(actor int, out *models.UserTokensOutput) {
	h.m.sessions = append(h.m.sessions, &session{
		actor: actor, iat: h.m.now.Truncate(time.Second), access: out.AccessToken, refresh: out.RefreshToken,
	})
}

func (h *history) mint(t *rapid.T) {
	i := rapid.IntRange(0, 1).Draw(t, "actor")
	out, err := h.d.mgr.Mint(context.Background(), h.d.actors[i])
	if h.m.keyExpired() {
		if !errors.Is(err, errExpiredSigningKey) {
			t.Fatalf("L12: Mint after the signing key expired, with nothing to rotate it = %v, %v; want a refusal", out, err)
		}
		return
	}
	if err != nil {
		t.Fatalf("L8: Mint(actor %d) = %v", i, err)
	}
	checkMint(t, h.d, h.m, i, out)
	h.record(i, out)
}

func (h *history) step(t *rapid.T) {
	h.m.now = h.m.now.Add(clockStep(t))
}

// rotate redeems a session's refresh token, sometimes with a database
// failure injected part way: the first append, the second, or the actor
// read.
func (h *history) rotate(t *rapid.T) {
	s := h.pick(t)
	want := h.m.expect(s, refreshKind, refreshKind)
	fault := rapid.IntRange(0, 6).Draw(t, "fault") // 1, 2: that append fails; 3: the actor read fails
	if want != live || fault > 3 || h.m.keyExpired() {
		fault = 0
	}
	switch fault {
	case 1, 2:
		h.d.bl.failAppend = h.d.bl.appends + fault
	case 3:
		h.d.actorsDB.fail = true
	}
	actor, out, err := h.d.mgr.Rotate(context.Background(), s.refresh)
	h.d.bl.failAppend, h.d.actorsDB.fail = 0, false

	switch {
	case want != live:
		if !matches(err, want) {
			t.Fatalf("L4/L2: Rotate of a %s refresh token = %v", want, err)
		}
	case h.m.keyExpired():
		// The new pair can't be signed, so the rotation rolls back and the
		// old pair survives (L7, L12).
		if !errors.Is(err, errExpiredSigningKey) {
			t.Fatalf("L12: Rotate after the signing key expired = %v, want a refusal", err)
		}
	case fault != 0:
		if err == nil {
			t.Fatalf("L7: Rotate with failure %d returned no error", fault)
		}
	default:
		if err != nil {
			t.Fatalf("L4: Rotate of a live refresh token = %v", err)
		}
		if actor.ID != h.d.actors[s.actor].ID {
			t.Fatalf("L4: Rotate returned actor %v, want %v", actor.ID, h.d.actors[s.actor].ID)
		}
		checkMint(t, h.d, h.m, s.actor, out)
		s.revoked = true
		h.record(s.actor, out)
	}
}

func (h *history) logout(t *rapid.T) {
	s := h.pick(t)
	fail := rapid.IntRange(0, 4).Draw(t, "fault") == 0
	if fail {
		h.d.bl.failAppend = h.d.bl.appends + 1
	}
	err := h.d.logout(s.access)
	h.d.bl.failAppend = 0
	switch {
	case fail && err == nil:
		t.Fatalf("L5: logout with a failing blacklist returned no error")
	case fail:
	case err != nil:
		t.Fatalf("L5: logout = %v", err)
	default:
		s.revoked = true
	}
}

func (h *history) reset(t *rapid.T) {
	i := rapid.IntRange(0, 1).Draw(t, "actor")
	fail := rapid.IntRange(0, 4).Draw(t, "fault") == 0
	h.d.bl.failPut = fail
	err := h.d.mgr.EndSessions(context.Background(), h.d.actors[i], "password_reset")
	h.d.bl.failPut = false
	switch {
	case fail && err == nil:
		t.Fatalf("L6: EndSessions with a failing blacklist returned no error")
	case fail:
	case err != nil:
		t.Fatalf("L6: EndSessions = %v", err)
	default:
		h.m.cutoffs[i] = h.m.now
	}
}

// race rotates a live session while a second request (another rotation
// of the same refresh token, or a logout) lands between Rotate's Verify
// and its writes. L4: of two rotations only one mints. L5: a logout that
// gets in first ends the session, and the rotation mints nothing.
func (h *history) race(t *rapid.T) {
	s := h.pick(t)
	if h.m.expect(s, refreshKind, refreshKind) != live || h.m.keyExpired() {
		t.Skip("the session is not live, or nothing can be signed")
	}
	byLogout := rapid.Bool().Draw(t, "byLogout")
	var rivalOut *models.UserTokensOutput
	var rivalErr error
	h.d.bl.afterActorRead = func() {
		if byLogout {
			rivalErr = h.d.logout(s.access)
			return
		}
		_, rivalOut, rivalErr = h.d.mgr.Rotate(context.Background(), s.refresh)
	}
	_, out, err := h.d.mgr.Rotate(context.Background(), s.refresh)
	h.d.bl.afterActorRead = nil

	if rivalErr != nil {
		t.Fatalf("L4/L5: the rival request (logout %v) failed: %v", byLogout, rivalErr)
	}
	if !errors.Is(err, errs.ErrTokenRevoked) {
		t.Fatalf("L4/L5: Rotate that lost the race (to a logout: %v) = %v, %v; want ErrTokenRevoked and no pair", byLogout, out, err)
	}
	s.revoked = true
	if !byLogout {
		checkMint(t, h.d, h.m, s.actor, rivalOut)
		h.record(s.actor, rivalOut)
	}
}

// apiProblem is how the API answers err: the same mapper main installs.
var apiProblem = problems.Mapper(errmap.Problem)

// readFault verifies a session's token while one database read inside
// Verify fails (L10).
func (h *history) readFault(t *rapid.T) {
	s := h.pick(t)
	k := tokenKind(rapid.IntRange(0, 1).Draw(t, "kind"))
	tok := s.access
	if k == refreshKind {
		tok = s.refresh
	}
	readErr := rapid.SampledFrom([]error{
		errors.New("dial tcp 10.0.0.5:5432: connect: connection refused"),
		context.DeadlineExceeded,
		&pgconn.PgError{Code: "57P01", Message: "terminating connection due to administrator command"},
	}).Draw(t, "readErr")
	if which := rapid.IntRange(0, 1).Draw(t, "failedRead"); which == 0 {
		h.d.mgr.InvalidateKeyCache()
		h.d.keys.failRead, h.d.keys.readErr = true, readErr
	} else {
		h.d.bl.failRead, h.d.bl.readErr = 1, readErr
	}
	err := h.d.verify(tok, k)
	fired := h.d.keys.readFired || h.d.bl.readFired
	h.d.keys.failRead, h.d.keys.readFired = false, false
	h.d.bl.failRead, h.d.bl.readFired = 0, false

	if !fired { // Verify answered before reaching that read
		if want := h.m.expect(s, k, k); !matches(err, want) {
			t.Fatalf("L1/L2: %s token verified = %v, want %s", k, err, want)
		}
		return
	}
	if err == nil {
		t.Fatalf("L10: Verify accepted a %s token while a database read failed (%v)", k, readErr)
	}
	p := apiProblem(err)
	if p.Status != http.StatusInternalServerError || p.Detail != "Internal Server Error" {
		t.Fatalf("L10: a failed database read (%v) answers %d %q, want a generic 500", readErr, p.Status, p.Detail)
	}
}

// defects are the ways a token signed with IdentityX's key can be
// malformed (L11).
var defects = []string{"no iat", "no exp", "no jti", "empty kid", "no kid", "numeric kid"}

// malformed re-signs a session's token with the real key and one defect,
// and presents it to Verify, Rotate and Revoke (L11).
func (h *history) malformed(t *rapid.T) {
	s := h.pick(t)
	base := s.access
	if rapid.Bool().Draw(t, "fromRefresh") {
		base = s.refresh
	}
	defect := rapid.SampledFrom(defects).Draw(t, "defect")
	tok := h.d.forge(t, base, defect)

	for _, as := range []tokenKind{accessKind, refreshKind} {
		err := h.d.verify(tok, as)
		if err == nil {
			t.Fatalf("L11: Verify accepted a token with %s as %s", defect, as)
		}
	}
	_, _, err := h.d.mgr.Rotate(context.Background(), tok)
	if err == nil {
		t.Fatalf("L11: Rotate accepted a token with %s", defect)
	}
	err = h.d.mgr.Revoke(context.Background(), tok)
	if err == nil {
		t.Fatalf("L11: Revoke accepted a token with %s", defect)
	}
}

// forge re-signs tok's claims with the real signing key, with one defect.
func (d *driver) forge(t *rapid.T, tok, defect string) string {
	claims := jwt.MapClaims{}
	_, err := crypto.OpenUnverified(tok, claims)
	if err != nil {
		t.Fatalf("forge: %v", err)
	}
	switch defect {
	case "no iat":
		delete(claims, "iat")
	case "no exp":
		delete(claims, "exp")
	case "no jti":
		delete(claims, "jti")
	}
	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	switch defect {
	case "empty kid":
		token.Header["kid"] = ""
	case "no kid":
	case "numeric kid":
		token.Header["kid"] = 42
	default:
		token.Header["kid"] = d.keys.key.ID.String()
	}
	payload, err := token.SigningString()
	if err != nil {
		t.Fatalf("forge: %v", err)
	}
	signed, err := testVault.SignToken([]byte(payload), d.kp)
	if err != nil {
		t.Fatalf("forge: %v", err)
	}
	return signed
}

func (h *history) garbage(t *rapid.T) {
	tokens := make([]string, 0, 2*len(h.m.sessions))
	for _, s := range h.m.sessions {
		tokens = append(tokens, s.access, s.refresh)
	}
	g := garbage(t, tokens)
	for _, as := range []tokenKind{accessKind, refreshKind} {
		err := h.d.verify(g, as)
		if err == nil {
			t.Fatalf("L9: Verify(%q as %s) accepted a token Mint never made", g, as)
		}
	}
	_, _, err := h.d.mgr.Rotate(context.Background(), g)
	if err == nil {
		t.Fatalf("L9: Rotate(%q) accepted a token Mint never made", g)
	}
}

// check runs after every step: every token ever issued, verified as both
// kinds, against the model.
func (h *history) check(t *rapid.T) {
	for n, s := range h.m.sessions {
		for _, k := range []tokenKind{accessKind, refreshKind} {
			tok := s.access
			if k == refreshKind {
				tok = s.refresh
			}
			for _, as := range []tokenKind{accessKind, refreshKind} {
				want := h.m.expect(s, k, as)
				err := h.d.verify(tok, as)
				if !matches(err, want) {
					t.Fatalf("L1/L2/L3: session %d (actor %d, issued %s, revoked %v, cutoff %v) %s token verified as %s: got %v, want %s (now %s)",
						n, s.actor, s.iat.Format(time.TimeOnly), s.revoked, cutoffString(h.m, s.actor), k, as, err, want, h.m.now.Format("15:04:05.000"))
				}
			}
		}
	}
}

func cutoffString(m *model, actor int) string {
	c, ok := m.cutoffs[actor]
	if !ok {
		return "none"
	}
	return c.Format("15:04:05.000")
}

// checkMint holds L8 on a pair Mint or Rotate just returned.
func checkMint(t *rapid.T, d *driver, m *model, actor int, out *models.UserTokensOutput) {
	if !out.AccessExpiresAt.Equal(m.now.Add(oracleAccessTTL)) || !out.RefreshExpiresAt.Equal(m.now.Add(oracleRefreshTTL)) {
		t.Fatalf("L8: stated expiries %v / %v, want now+%v / now+%v", out.AccessExpiresAt, out.RefreshExpiresAt, oracleAccessTTL, oracleRefreshTTL)
	}
	if out.Domain != oracleIssuer {
		t.Fatalf("L8: Domain = %q, want the issuer %q", out.Domain, oracleIssuer)
	}
	c := &models.AccessClaims{}
	_, err := crypto.OpenUnverified(out.AccessToken, c)
	if err != nil {
		t.Fatalf("L8: access token does not open: %v", err)
	}
	a := d.actors[actor]
	if c.Sub.ID != a.ID {
		t.Fatalf("L8: access token names %v, want %v", c.Sub.ID, a.ID)
	}
	wantAud, wantDomain := oracleIssuer, ""
	if a.ProjectID != nil {
		wantAud, wantDomain = a.ProjectID.String(), *d.project.Domain
	}
	gotDomain := ""
	if c.Sub.Domain != nil {
		gotDomain = *c.Sub.Domain
	}
	if strings.Join(c.Audience, ",") != wantAud || gotDomain != wantDomain {
		t.Fatalf("L8: audience %v domain %q, want %q domain %q", c.Audience, gotDomain, wantAud, wantDomain)
	}
}
