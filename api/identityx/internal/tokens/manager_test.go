package tokens

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/testseed"
	"IdentityX/models"
	"lib/crypto"

	"github.com/TrieOH/ts/kit/testdb"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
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
	}, WithClock(func() time.Time { return f.now }), WithTx(w.Tx))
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

// entries is what the blacklist holds, by target.
func (f *fixture) entries() map[string]models.BlacklistEntry {
	f.t.Helper()
	rows, err := f.Pool.Query(context.Background(), `SELECT target, reason, created_by_actor_id, expires_at FROM blacklist_entries`)
	if err != nil {
		f.t.Fatalf("read blacklist: %v", err)
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (e models.BlacklistEntry, err error) {
		return e, row.Scan(&e.Target, &e.Reason, &e.CreatedByActorID, &e.ExpiresAt)
	})
	if err != nil {
		f.t.Fatalf("read blacklist: %v", err)
	}
	out := make(map[string]models.BlacklistEntry, len(found))
	for _, e := range found {
		out[e.Target] = e
	}
	return out
}

// blacklistDown makes every write to the blacklist fail.
func (f *fixture) blacklistDown() {
	f.t.Helper()
	f.Exec(`ALTER TABLE blacklist_entries ADD CONSTRAINT down CHECK (false) NOT VALID`)
	f.t.Cleanup(func() { f.Exec(`ALTER TABLE blacklist_entries DROP CONSTRAINT down`) })
}

func (f *fixture) sign(claims jwt.Claims, kid any) string {
	f.t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	if kid != nil {
		token.Header["kid"] = kid
	}
	payload, err := token.SigningString()
	if err != nil {
		f.t.Fatalf("SigningString: %v", err)
	}
	signed, err := testseed.Vault.SignToken([]byte(payload), f.key.ToKeyPair())
	if err != nil {
		f.t.Fatalf("SignToken: %v", err)
	}
	return signed
}

// signAccess signs an access token for the fixture actor with the fixture
// key, whose kid header says kid.
func (f *fixture) signAccess(kid any) string {
	f.t.Helper()
	return f.sign(models.AccessClaims{
		Sub:       models.AccessSub{ID: f.actor.ID, ProjectID: f.actor.ProjectID, Email: f.actor.Email, Type: f.actor.Type},
		ExpiresAt: jwt.NewNumericDate(f.now.Add(testAccessTTL)),
		Issuer:    testIssuer, ID: uuid.New().String(), IssuedAt: jwt.NewNumericDate(f.now),
	}, kid)
}

// signExpiredRefresh signs a refresh token with the fixture key that is
// already past its expiry.
func (f *fixture) signExpiredRefresh() string {
	f.t.Helper()
	return f.sign(models.RefreshClaims{
		Sub:       models.RefreshSub{ID: f.actor.ID, ProjectID: nil, AccessJTI: uuid.New()},
		ExpiresAt: jwt.NewNumericDate(f.now.Add(-time.Hour)),
		Issuer:    testIssuer, ID: uuid.New().String(), IssuedAt: jwt.NewNumericDate(f.now.Add(-2 * time.Hour)),
	}, f.key.ID)
}

func openAccess(t *testing.T, tokenStr string) *models.AccessClaims {
	t.Helper()
	claims := &models.AccessClaims{}
	_, err := crypto.OpenUnverified(tokenStr, claims)
	if err != nil {
		t.Fatalf("OpenUnverified access: %v", err)
	}
	return claims
}

func openRefresh(t *testing.T, tokenStr string) *models.RefreshClaims {
	t.Helper()
	claims := &models.RefreshClaims{}
	_, err := crypto.OpenUnverified(tokenStr, claims)
	if err != nil {
		t.Fatalf("OpenUnverified refresh: %v", err)
	}
	return claims
}

// ── Verify ───────────────────────────────────────────────────────────────

func TestVerifyValidToken(t *testing.T) {
	f := newFixture(t)

	claims := &models.AccessClaims{}
	err := f.mgr.Verify(context.Background(), f.mint().AccessToken, claims)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if claims.Sub.ID != f.actor.ID {
		t.Fatalf("claims must be populated from the token, got %v", claims.Sub.ID)
	}
}

func TestVerifyRejectsBlacklistedToken(t *testing.T) {
	f := newFixture(t)
	out := f.mint()
	f.Exec(`INSERT INTO blacklist_entries (type, target) VALUES ('token', $1)`, openAccess(t, out.AccessToken).ID)

	err := f.verify(out.AccessToken)
	if !errors.Is(err, errs.ErrTokenRevoked) {
		t.Fatalf("want unauthorized for a revoked token, got %v", err)
	}
}

func TestVerifyRejectsBadSignature(t *testing.T) {
	f := newFixture(t)
	out := f.mint()

	err := f.verify(out.AccessToken[:len(out.AccessToken)-2] + "xx")
	if !errors.Is(err, errs.ErrInvalidToken) {
		t.Fatalf("want unauthorized for a tampered token, got %v", err)
	}
}

func TestVerifyMissingKid(t *testing.T) {
	f := newFixture(t)

	err := f.verify(f.signAccess(nil))
	if !errors.Is(err, errs.ErrMissingKID) {
		t.Fatalf("want unauthorized for a kid-less token, got %v", err)
	}
}

func TestVerifyFollowsTheSigningKeysStatus(t *testing.T) {
	for status, want := range map[models.CryptoKeyStatus]error{
		models.CryptoKeyStatusRevoked:  errs.ErrSigningKeyRevoked,
		models.CryptoKeyStatusRetired:  errs.ErrSigningKeyRetired,
		models.CryptoKeyStatusRetiring: nil, // tokens in flight
	} {
		t.Run(string(status), func(t *testing.T) {
			f := newFixture(t)
			f.setKey(status)
			err := f.verify(f.signAccess(f.key.ID))
			if !errors.Is(err, want) {
				t.Fatalf("got %v, want %v", err, want)
			}
		})
	}
}

func TestVerifyOutdatedKey(t *testing.T) {
	f := newFixture(t)

	err := f.verify(f.signAccess(uuid.New()))
	if !errors.Is(err, errs.ErrOutdatedToken) {
		t.Fatalf("want unauthorized for an outdated key, got %v", err)
	}
}

func TestVerifyRejectsRefreshTokenAsAccess(t *testing.T) {
	f := newFixture(t)

	err := f.verify(f.mint().RefreshToken)
	if !errors.Is(err, errs.ErrInvalidToken) {
		t.Fatalf("want invalid token for a refresh token used as an access token, got %v", err)
	}
}

func TestVerifyAcceptsEachKindForItsOwnUse(t *testing.T) {
	f := newFixture(t)
	out := f.mint()

	err := f.verify(out.AccessToken)
	if err != nil {
		t.Fatalf("access token as access: %v", err)
	}
	err = f.mgr.Verify(context.Background(), out.RefreshToken, &models.RefreshClaims{})
	if err != nil {
		t.Fatalf("refresh token as refresh: %v", err)
	}
}

// ── Mint ─────────────────────────────────────────────────────────────────

func TestMintPinsLifetimesFromConfig(t *testing.T) {
	f := newFixture(t)
	out := f.mint()

	if !out.AccessExpiresAt.Equal(f.now.Add(testAccessTTL)) {
		t.Fatalf("access expires = %v, want %v", out.AccessExpiresAt, f.now.Add(testAccessTTL))
	}
	if !out.RefreshExpiresAt.Equal(f.now.Add(testRefreshTTL)) {
		t.Fatalf("refresh expires = %v, want %v", out.RefreshExpiresAt, f.now.Add(testRefreshTTL))
	}
	if out.Domain != testIssuer {
		t.Fatalf("domain = %q, want the configured issuer %q", out.Domain, testIssuer)
	}
}

func TestMintLinksRefreshToAccessJTI(t *testing.T) {
	f := newFixture(t)
	out := f.mint()

	access := openAccess(t, out.AccessToken)
	refresh := openRefresh(t, out.RefreshToken)
	if refresh.Sub.AccessJTI.String() != access.ID {
		t.Fatalf("refresh must anchor the access jti: refresh=%s access=%s", refresh.Sub.AccessJTI, access.ID)
	}
	if access.Sub.ID != f.actor.ID || refresh.Sub.ID != f.actor.ID {
		t.Fatalf("both tokens must carry the actor id")
	}
	if access.Issuer != testIssuer || refresh.Issuer != testIssuer {
		t.Fatalf("both tokens must carry the configured issuer")
	}
}

func TestMintAudienceAndDomain(t *testing.T) {
	f := newFixture(t)

	platform := openAccess(t, f.mint().AccessToken)
	if len(platform.Audience) != 1 || platform.Audience[0] != testIssuer || platform.Sub.Domain != nil {
		t.Fatalf("platform token: aud=%v domain=%v; want the issuer and no domain", platform.Audience, platform.Sub.Domain)
	}

	const domain = "payssage.trieoh.com"
	projectID := f.AProject("payssage").ID
	f.SigningKey(&projectID)
	f.Exec(`UPDATE projects SET domain = $2, domain_token = 'token' WHERE id = $1`, projectID, domain)
	f.actor = f.Actor("user@example.com", testseed.InProject(projectID))

	unverified := openAccess(t, f.mint().AccessToken)
	if len(unverified.Audience) != 1 || unverified.Audience[0] != projectID.String() || unverified.Sub.Domain != nil {
		t.Fatalf("unverified project token: aud=%v domain=%v; want the project id and no domain", unverified.Audience, unverified.Sub.Domain)
	}

	f.Exec(`UPDATE projects SET domain_verified_at = NOW() WHERE id = $1`, projectID)
	verified := openAccess(t, f.mint().AccessToken)
	if verified.Sub.Domain == nil || *verified.Sub.Domain != domain || verified.Issuer != testIssuer {
		t.Fatalf("verified project token: domain=%v iss=%q; want %q and the issuer", verified.Sub.Domain, verified.Issuer, domain)
	}
}

// ── Rotate ───────────────────────────────────────────────────────────────

func TestRotateBlacklistsOldPairAndMintsNew(t *testing.T) {
	f := newFixture(t)
	old := f.mint()

	actor, out, err := f.mgr.Rotate(context.Background(), old.RefreshToken)
	if err != nil {
		t.Fatalf("Rotate: %v", err)
	}
	if actor == nil || actor.ID != f.actor.ID {
		t.Fatalf("Rotate must return the refreshed actor, got %+v", actor)
	}
	if out.AccessToken == "" || out.RefreshToken == "" {
		t.Fatal("want a fresh pair")
	}
	if out.RefreshToken == old.RefreshToken || out.AccessToken == old.AccessToken {
		t.Fatal("rotation must mint a new pair, not reuse the old tokens")
	}

	entries := f.entries()
	for _, target := range []string{openAccess(t, old.AccessToken).ID, openRefresh(t, old.RefreshToken).ID} {
		e, ok := entries[target]
		if !ok {
			t.Fatalf("rotation must blacklist the old refresh and the access token it anchors, got %v", entries)
		}
		if e.Reason == nil || *e.Reason != "refresh" {
			t.Fatalf("rotation entries must carry reason %q, got %v", "refresh", e.Reason)
		}
		if e.CreatedByActorID == nil || *e.CreatedByActorID != f.actor.ID {
			t.Fatalf("rotation entries must be stamped with the actor, got %v", e.CreatedByActorID)
		}
	}
}

func TestRotateRejectsAUsedRefresh(t *testing.T) {
	f := newFixture(t)
	old := f.mint()
	_, _, err := f.mgr.Rotate(context.Background(), old.RefreshToken)
	if err != nil {
		t.Fatalf("first Rotate: %v", err)
	}

	_, _, err = f.mgr.Rotate(context.Background(), old.RefreshToken)
	if !errors.Is(err, errs.ErrTokenRevoked) {
		t.Fatalf("want unauthorized for a revoked refresh token, got %v", err)
	}
}

func TestRotateRejectsAccessToken(t *testing.T) {
	f := newFixture(t)

	_, _, err := f.mgr.Rotate(context.Background(), f.mint().AccessToken)
	if !errors.Is(err, errs.ErrInvalidToken) {
		t.Fatalf("want invalid token for an access token used to refresh, got %v", err)
	}
	if entries := f.entries(); len(entries) != 0 {
		t.Fatalf("a refused rotation must blacklist nothing, got %v", entries)
	}
}

func TestRotateRejectsGarbageRefresh(t *testing.T) {
	_, _, err := newFixture(t).mgr.Rotate(context.Background(), "garbage")
	if err == nil {
		t.Fatal("want an error for a garbage refresh token")
	}
}

// A key is retired only after every token it signed has expired, so an
// expired token signed by one answers "expired", not "key retired".
func TestRotateRejectsExpiredRefresh(t *testing.T) {
	for _, status := range []models.CryptoKeyStatus{models.CryptoKeyStatusActive, models.CryptoKeyStatusRetired} {
		t.Run("under a key that is "+string(status), func(t *testing.T) {
			f := newFixture(t)
			f.setKey(status)
			_, _, err := f.mgr.Rotate(context.Background(), f.signExpiredRefresh())
			if !errors.Is(err, errs.ErrTokenExpired) {
				t.Fatalf("want token expired for an expired refresh token, got %v", err)
			}
		})
	}
}

func TestRotateFailsClosedOnAppendError(t *testing.T) {
	f := newFixture(t)
	old := f.mint()
	f.blacklistDown()

	_, _, err := f.mgr.Rotate(context.Background(), old.RefreshToken)
	if err == nil {
		t.Fatal("rotation must fail when the old pair cannot be blacklisted")
	}
	err = f.verify(old.AccessToken)
	if err != nil {
		t.Fatalf("the old pair must survive a failed rotation, got %v", err)
	}
}

// ── Revoke ───────────────────────────────────────────────────────────────

func TestRevokeBlacklistsTheAccessTokenForTheSessionLifetime(t *testing.T) {
	f := newFixture(t)
	pair := f.mint()

	err := f.mgr.Revoke(context.Background(), pair.AccessToken)
	if err != nil {
		t.Fatalf("Revoke: %v", err)
	}

	access, entries := openAccess(t, pair.AccessToken), f.entries()
	e, ok := entries[access.ID]
	if !ok || len(entries) != 1 {
		t.Fatalf("logout must blacklist the access token alone, got %v", entries)
	}
	if e.Reason == nil || *e.Reason != "logout" {
		t.Fatalf("logout entries must carry reason %q, got %v", "logout", e.Reason)
	}
	// identity is derived from the claims, not from request context
	if e.CreatedByActorID == nil || *e.CreatedByActorID != f.actor.ID {
		t.Fatalf("logout entries must be stamped with the actor from the claims, got %v", e.CreatedByActorID)
	}
	// The entry also refuses the session's refresh token, so it must
	// outlive it, not the access token.
	want := access.IssuedAt.Add(testRefreshTTL)
	if e.ExpiresAt == nil || !e.ExpiresAt.Equal(want) {
		t.Fatalf("logout entry must expire with the session's refresh token at %v, got %v", want, e.ExpiresAt)
	}
}

func TestRevokeRejectsInvalidAccess(t *testing.T) {
	f := newFixture(t)

	err := f.mgr.Revoke(context.Background(), "garbage")
	if !errors.Is(err, errs.ErrInvalidAccessToken) {
		t.Fatalf("want unauthorized for an invalid access token, got %v", err)
	}
	if len(f.entries()) != 0 {
		t.Fatal("an invalid access token must not blacklist anything")
	}
}

func TestRevokeFailsClosedOnAppendError(t *testing.T) {
	f := newFixture(t)
	pair := f.mint()
	f.blacklistDown()

	err := f.mgr.Revoke(context.Background(), pair.AccessToken)
	if err == nil {
		t.Fatal("logout must fail when the access token cannot be blacklisted")
	}
}

// ── Concurrent rotation and ended sessions ───────────────────────────────

// Rotations sent at once can all pass Verify before any has written.
func TestRotateRefusesARefreshTokenAnotherRotationClaimed(t *testing.T) {
	f := newFixture(t)
	old := f.mint()
	const n = 4
	results := make(chan error, n)
	for range n {
		go func() {
			_, _, err := f.mgr.Rotate(context.Background(), old.RefreshToken)
			results <- err
		}()
	}
	rotated := 0
	for range n {
		err := <-results
		switch {
		case err == nil:
			rotated++
		case !errors.Is(err, errs.ErrTokenRevoked):
			t.Errorf("want token revoked when another rotation claimed the refresh token, got %v", err)
		}
	}
	if rotated != 1 {
		t.Fatalf("%d rotations of one refresh token went through, want 1", rotated)
	}
}

func TestEndSessionsRefusesTokensSignedBefore(t *testing.T) {
	f := newFixture(t)
	old := f.mint()

	f.tick(time.Minute)
	err := f.mgr.EndSessions(context.Background(), f.actor, "password_reset")
	if err != nil {
		t.Fatalf("EndSessions: %v", err)
	}

	err = f.verify(old.AccessToken)
	if !errors.Is(err, errs.ErrTokenRevoked) {
		t.Fatalf("want the old access token revoked, got %v", err)
	}
	_, _, err = f.mgr.Rotate(context.Background(), old.RefreshToken)
	if !errors.Is(err, errs.ErrTokenRevoked) {
		t.Fatalf("want the old refresh token revoked, got %v", err)
	}
}

func TestEndSessionsKeepsTokensSignedAfter(t *testing.T) {
	f := newFixture(t)
	err := f.mgr.EndSessions(context.Background(), f.actor, "password_reset")
	if err != nil {
		t.Fatalf("EndSessions: %v", err)
	}

	// A login in the reset's own second is refused: nothing minted in that
	// second survives. One in the next second works.
	err = f.verify(f.mint().AccessToken)
	if !errors.Is(err, errs.ErrTokenRevoked) {
		t.Fatalf("want a token minted in the reset's second refused, got %v", err)
	}
	f.tick(f.now.Truncate(time.Second).Add(time.Second).Sub(f.now))
	err = f.verify(f.mint().AccessToken)
	if err != nil {
		t.Fatalf("want a token minted after the cutoff's second to verify, got %v", err)
	}
}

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
