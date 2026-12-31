package oracles_test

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
//     (features/keys) holds the rotate-on-demand half.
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
//   - Postgres and the app share one clock (testdb.Clock), so skew between
//     Postgres NOW() and the app clock is not modelled.
//   - Revoke trusts its access token: the auth middleware verifies the
//     bearer before logout runs, so Revoke is only given tokens Mint made.
//   - Races are modelled at one point only: a second rotation, or a
//     logout, landing between a Rotate's Verify and its writes.

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"IdentityX/gen/cachetags"
	"IdentityX/gen/errs"
	"IdentityX/gen/problems"
	"IdentityX/internal/app"
	"IdentityX/internal/features/sessions"
	"IdentityX/internal/testsetup"
	"IdentityX/models"
	"lib/crypto"

	"github.com/TrieOH/ts/kit/cache"
	"github.com/TrieOH/ts/kit/testdb"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"pgregory.net/rapid"
)

const (
	oracleIssuer     = "idx-oracle"
	oracleAccessTTL  = 15 * time.Minute
	oracleRefreshTTL = 24 * time.Hour
)

// ── Database ─────────────────────────────────────────────────────────────

// faults is what goes wrong in the database: before is called with each query
// about to run, and fails it with the error it gives. Nil when all is well.
type faults struct{ before func(sql string) error }

var errTokenFault = errors.New("injected database failure")

// failNth fails the nth time a query runs from now on, and reports in fired
// that it did.
func (f *faults) failNth(query string, n int, err error) (fired *bool) {
	fired = new(false)
	f.before = func(sql string) error {
		if !testsetup.IsQuery(sql, query) {
			return nil
		}
		n--
		if n != 0 {
			return nil
		}
		*fired = true
		return err
	}
	return fired
}

// rivalBefore runs another request once, right before a query runs.
func (f *faults) rivalBefore(query string, rival func()) {
	f.before = func(sql string) error {
		if testsetup.IsQuery(sql, query) {
			f.before = nil
			rival()
		}
		return nil
	}
}

func (f *faults) clear() { f.before = nil }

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

type tokenSession struct {
	actor   int
	iat     time.Time // whole seconds, as the JWT holds it
	access  string
	refresh string
	revoked bool // by a rotation or a logout
}

type tokenModel struct {
	now        time.Time
	sessions   []*tokenSession
	cutoffs    map[int]time.Time // actor → last EndSessions time
	keyExpires time.Time         // the signing key's expires_at
}

// keyExpired: the signing key is past its lifetime, and this oracle wires
// no key lifecycle to rotate it.
func (m *tokenModel) keyExpired() bool { return !m.now.Before(m.keyExpires) }

func (m *tokenModel) ttl(k tokenKind) time.Duration {
	if k == accessKind {
		return oracleAccessTTL
	}
	return oracleRefreshTTL
}

// expect is the model's answer to Verify(token of kind k, as kind as).
func (m *tokenModel) expect(s *tokenSession, k, as tokenKind) verdict {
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

// tokenDB is the database every history runs in, one after the other: an
// actor on the platform, one in a project with a verified domain.
type tokenDB struct {
	*testsetup.World

	clock   *testdb.Clock
	faults  *faults
	actors  [2]*models.Actor
	project *models.Project
}

func newTokenDB(t *testing.T) *tokenDB {
	t.Helper()
	w, clock := testsetup.At(t, time.Now())
	f := &faults{}
	db := &tokenDB{clock: clock, faults: f, project: w.AProject("oracle"), World: w.Hook(func(sql string) error {
		if f.before == nil {
			return nil
		}
		return f.before(sql)
	})}
	db.project.Domain = new("app.example.com")
	db.Exec(`UPDATE projects SET domain = $2, domain_token = 'token', domain_verified_at = NOW() WHERE id = $1`, db.project.ID, db.project.Domain)
	db.actors[0] = db.Actor("alice@example.com")
	db.actors[1] = db.Actor("bob@example.com", testsetup.InProject(db.project.ID))
	return db
}

type driver struct {
	*tokenDB

	mgr *sessions.Manager
	key *models.CryptoKey // signs malformed tokens, as the real key does
}

// newDriver starts a history over: no blacklist, and a signing key in each
// scope that lasts until keyExpires.
func newDriver(db *tokenDB, m *tokenModel) *driver {
	db.faults.clear()
	db.Exec(`DELETE FROM blacklist_entries`)
	db.Exec(`DELETE FROM crypto_keys`)
	d := &driver{tokenDB: db, key: db.SigningKey(nil)}
	db.SigningKey(&db.project.ID)
	db.Exec(`UPDATE crypto_keys SET expires_at = $1`, m.keyExpires)
	db.clock.Set(m.now)
	d.mgr = sessions.NewManager(db.DB, sessions.Config{
		Issuer: oracleIssuer, AccessTTL: oracleAccessTTL, RefreshTTL: oracleRefreshTTL, Vault: testsetup.Vault,
	}, sessions.WithClock(func() time.Time { return m.now }))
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
	db := newTokenDB(t)
	rapid.Check(t, func(t *rapid.T) {
		// Start ahead of the wall clock: the JWT library checks expiry
		// against it, and the model clock only moves forward from here.
		start := time.Now().Truncate(time.Second).Add(2*time.Second +
			time.Duration(rapid.IntRange(0, 999).Draw(t, "startMs"))*time.Millisecond)
		h := &tokenHistory{m: &tokenModel{now: start, cutoffs: map[int]time.Time{}}}
		// The signing key's lifetime ends somewhere in the history; with no
		// key lifecycle wired, nothing rotates it (L12).
		h.m.keyExpires = start.Add(time.Duration(rapid.IntRange(1, 96).Draw(t, "keyLifeH")) * time.Hour)
		h.d = newDriver(db, h.m)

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

// tokenHistory is one generated sequence of calls: the model and the driver
// side by side. Each action calls the real Manager and updates the model.
type tokenHistory struct {
	m *tokenModel
	d *driver
}

func (h *tokenHistory) pick(t *rapid.T) *tokenSession {
	if len(h.m.sessions) == 0 {
		t.Skip("no session yet")
	}
	return h.m.sessions[rapid.IntRange(0, len(h.m.sessions)-1).Draw(t, "session")]
}

func (h *tokenHistory) record(actor int, out *models.UserTokensOutput) {
	h.m.sessions = append(h.m.sessions, &tokenSession{
		actor: actor, iat: h.m.now.Truncate(time.Second), access: out.AccessToken, refresh: out.RefreshToken,
	})
}

func (h *tokenHistory) mint(t *rapid.T) {
	i := rapid.IntRange(0, 1).Draw(t, "actor")
	out, err := h.d.mgr.Mint(context.Background(), h.d.actors[i])
	if h.m.keyExpired() {
		if !errors.Is(err, sessions.ErrExpiredSigningKey) {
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

func (h *tokenHistory) step(t *rapid.T) {
	h.m.now = h.m.now.Add(clockStep(t))
	h.d.clock.Set(h.m.now)
}

// rotate redeems a session's refresh token, sometimes with a database
// failure injected part way: the first append, the second, or the actor
// read.
func (h *tokenHistory) rotate(t *rapid.T) {
	s := h.pick(t)
	want := h.m.expect(s, refreshKind, refreshKind)
	fault := rapid.IntRange(0, 6).Draw(t, "fault") // 1, 2: that append fails; 3: the actor read fails
	if want != live || fault > 3 || h.m.keyExpired() {
		fault = 0
	}
	switch fault {
	case 1, 2:
		h.d.faults.failNth("AppendBlacklistEntry", fault, errTokenFault)
	case 3:
		h.d.faults.failNth("GetActorByID", 1, errTokenFault)
	}
	actor, out, err := h.d.mgr.Rotate(context.Background(), s.refresh)
	h.d.faults.clear()

	switch {
	case want != live:
		if !matches(err, want) {
			t.Fatalf("L4/L2: Rotate of a %s refresh token = %v", want, err)
		}
	case h.m.keyExpired():
		// The new pair can't be signed, so the rotation rolls back and the
		// old pair survives (L7, L12).
		if !errors.Is(err, sessions.ErrExpiredSigningKey) {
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

func (h *tokenHistory) logout(t *rapid.T) {
	s := h.pick(t)
	fail := rapid.IntRange(0, 4).Draw(t, "fault") == 0
	if fail {
		h.d.faults.failNth("AppendBlacklistEntry", 1, errTokenFault)
	}
	err := h.d.logout(s.access)
	h.d.faults.clear()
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

func (h *tokenHistory) reset(t *rapid.T) {
	i := rapid.IntRange(0, 1).Draw(t, "actor")
	fail := rapid.IntRange(0, 4).Draw(t, "fault") == 0
	if fail {
		h.d.faults.failNth("PutBlacklistEntry", 1, errTokenFault)
	}
	err := h.d.mgr.EndSessions(context.Background(), h.d.actors[i], "password_reset")
	h.d.faults.clear()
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
func (h *tokenHistory) race(t *rapid.T) {
	s := h.pick(t)
	if h.m.expect(s, refreshKind, refreshKind) != live || h.m.keyExpired() {
		t.Skip("the session is not live, or nothing can be signed")
	}
	byLogout := rapid.Bool().Draw(t, "byLogout")
	var rivalOut *models.UserTokensOutput
	var rivalErr error
	h.d.faults.rivalBefore("AppendBlacklistEntry", func() {
		if byLogout {
			rivalErr = h.d.logout(s.access)
			return
		}
		_, rivalOut, rivalErr = h.d.mgr.Rotate(context.Background(), s.refresh)
	})
	_, out, err := h.d.mgr.Rotate(context.Background(), s.refresh)
	h.d.faults.clear()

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
var apiProblem = problems.Mapper(app.Problem)

// readFault verifies a session's token while one database read inside
// Verify fails (L10).
func (h *tokenHistory) readFault(t *rapid.T) {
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
	read := "ListActiveBlacklistEntriesForVerify"
	if rapid.IntRange(0, 1).Draw(t, "failedRead") == 0 {
		cache.Forget(context.Background(), cachetags.SigningKeys)
		read = "GetCryptoKeyByID"
	}
	fired := h.d.faults.failNth(read, 1, readErr)
	err := h.d.verify(tok, k)
	h.d.faults.clear()

	if !*fired { // Verify answered before reaching that read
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
func (h *tokenHistory) malformed(t *rapid.T) {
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
		token.Header["kid"] = d.key.ID.String()
	}
	payload, err := token.SigningString()
	if err != nil {
		t.Fatalf("forge: %v", err)
	}
	signed, err := testsetup.Vault.SignToken([]byte(payload), d.key.ToKeyPair())
	if err != nil {
		t.Fatalf("forge: %v", err)
	}
	return signed
}

func (h *tokenHistory) garbage(t *rapid.T) {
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
func (h *tokenHistory) check(t *rapid.T) {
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

func cutoffString(m *tokenModel, actor int) string {
	c, ok := m.cutoffs[actor]
	if !ok {
		return "none"
	}
	return c.Format("15:04:05.000")
}

// checkMint holds L8 on a pair Mint or Rotate just returned.
func checkMint(t *rapid.T, d *driver, m *tokenModel, actor int, out *models.UserTokensOutput) {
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
