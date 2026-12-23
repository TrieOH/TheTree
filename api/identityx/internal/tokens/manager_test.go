package tokens

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/models"
	"IdentityX/ports"
	"lib/crypto"

	"github.com/TrieOH/ts/kit/database"

	"github.com/golang-jwt/jwt/v5"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

const (
	testIssuer     = "test-issuer"
	testAccessTTL  = 15 * time.Minute
	testRefreshTTL = 24 * time.Hour
)

// fixture wires a Manager over per-test mockio mocks plus a real key pair,
// so tests mint, rotate, and revoke real signed tokens through the seam.
// Blacklist appends are collected into appended; appendErr forces a
// fail-closed path; revoked is consulted at call time, so tests can mark a
// jti revoked after minting.
type fixture struct {
	projects    ports.ProjectRepo
	mgr         *Manager
	keys        ports.CryptoKeysRepo
	bl          ports.BlacklistRepo
	actors      ports.ActorRepo
	key         models.CryptoKey
	resolvedKey models.CryptoKey
	keyNotFound bool
	kp          *crypto.KeyPair
	actor       models.Actor
	now         time.Time
	revoked     map[string]bool
	appended    []models.BlacklistEntry
	appendErr   error
	appendCalls int
	// ended holds each actor's EndSessions cutoff, keyed by actor id.
	ended map[string]time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctrl := mock.NewMockController(t)

	kp, err := testVault.GenerateKeyPair("signing")
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}
	email := new("actor@trieoh.com")
	actor := models.Actor{ID: uuid.New(), Email: email, Type: models.HumanActorType}
	key := models.CryptoKey{
		ID: uuid.New(), Type: models.SigningCryptoKeyType, Status: models.CryptoKeyStatusActive,
		PublicKey: kp.Public, EncryptedPrivateKey: kp.EncryptedPrivate, Algorithm: kp.Algorithm,
	}

	f := &fixture{key: key, resolvedKey: key, kp: kp, actor: actor, revoked: map[string]bool{}, ended: map[string]time.Time{}}

	keys := mock.Mock[ports.CryptoKeysRepo](ctrl)
	mock.When(keys.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).
		ThenAnswer(func(_ []any) []any {
			if f.keyNotFound {
				return []any{nil, database.ErrNotFound}
			}
			return []any{&f.resolvedKey, nil}
		})
	mock.When(keys.GetActive(mock.AnyContext(), mock.Equal(models.SigningCryptoKeyType), mock.Any[*uuid.UUID]())).
		ThenReturn(&key, nil)

	bl := mock.Mock[ports.BlacklistRepo](ctrl)
	mock.When(bl.Append(mock.AnyContext(), mock.Any[models.BlacklistEntry]())).
		ThenAnswer(func(args []any) []any {
			f.appendCalls++
			if f.appendErr != nil {
				return []any{false, f.appendErr}
			}
			entry := args[1].(models.BlacklistEntry)
			// Like ON CONFLICT DO NOTHING: an entry already there is not added.
			if f.revoked[entry.Target] || hasTarget(f.appended, entry.Target) {
				return []any{false, nil}
			}
			f.appended = append(f.appended, entry)
			return []any{true, nil}
		})
	mock.When(bl.Put(mock.AnyContext(), mock.Any[models.BlacklistEntry]())).
		ThenAnswer(func(args []any) []any {
			entry := args[1].(models.BlacklistEntry)
			f.ended[entry.Target] = f.now
			return []any{nil}
		})
	mock.When(bl.ListActiveForVerify(mock.AnyContext(), mock.Any[[]string](), mock.Any[string]())).
		ThenAnswer(func(args []any) []any {
			tokenTargets := args[1].([]string)
			actorTarget := args[2].(string)
			var out []models.BlacklistEntry
			for _, target := range tokenTargets {
				if f.revoked[target] {
					out = append(out, models.BlacklistEntry{Target: target, Type: models.BlacklistEntryTypeToken})
				}
			}
			if cutoff, ok := f.ended[actorTarget]; ok {
				out = append(out, models.BlacklistEntry{Target: actorTarget, Type: models.BlacklistEntryTypeActor, CreatedAt: cutoff})
			}
			return []any{out, nil}
		})

	actors := mock.Mock[ports.ActorRepo](ctrl)
	mock.When(actors.GetByID(mock.AnyContext(), mock.Equal(actor.ID))).ThenReturn(&actor, nil)

	f.projects = mock.Mock[ports.ProjectRepo](ctrl)
	f.now = time.Now().UTC()
	f.mgr = NewManager(keys, bl, actors, f.projects, Config{
		Issuer:     testIssuer,
		AccessTTL:  testAccessTTL,
		RefreshTTL: testRefreshTTL,
		Vault:      testVault,
	}, WithClock(func() time.Time { return f.now }))
	f.keys = keys
	f.bl = bl
	f.actors = actors
	return f
}

// mint signs a fresh pair through the Manager's own Mint.
func (f *fixture) mint(t *testing.T) *models.UserTokensOutput {
	t.Helper()
	out, err := f.mgr.Mint(context.Background(), &f.actor)
	if err != nil {
		t.Fatalf("Mint: %v", err)
	}
	return out
}

// stubKey replaces the resolved signing key (e.g. with a revoked one).
func (f *fixture) stubKey(key *models.CryptoKey) {
	f.resolvedKey = *key
	f.mgr.InvalidateKeyCache()
}

func (f *fixture) stubKeyNotFound() {
	f.keyNotFound = true
	f.mgr.InvalidateKeyCache()
}

// signAccess mints an access token for the fixture actor with the fixture
// key, optionally without a kid header.
func (f *fixture) signAccess(t *testing.T, withoutKid bool) string {
	t.Helper()
	claims := models.AccessClaims{
		Sub:       models.AccessSub{ID: f.actor.ID, ProjectID: f.actor.ProjectID, Email: f.actor.Email, Type: f.actor.Type},
		ExpiresAt: jwt.NewNumericDate(f.now.Add(testAccessTTL)),
		Issuer:    testIssuer, ID: uuid.New().String(), IssuedAt: jwt.NewNumericDate(f.now),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	if !withoutKid {
		token.Header["kid"] = f.key.ID
	}
	payload, err := token.SigningString()
	if err != nil {
		t.Fatalf("SigningString: %v", err)
	}
	signed, err := testVault.SignToken([]byte(payload), f.kp)
	if err != nil {
		t.Fatalf("SignToken: %v", err)
	}
	return signed
}

// mintExpiredRefresh signs a refresh token with the fixture key that is
// already past its expiry.
func (f *fixture) mintExpiredRefresh(t *testing.T) string {
	t.Helper()
	claims := models.RefreshClaims{
		Sub:       models.RefreshSub{ID: f.actor.ID, ProjectID: nil, AccessJTI: uuid.New()},
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Hour)),
		Issuer:    testIssuer, ID: uuid.New().String(), IssuedAt: jwt.NewNumericDate(time.Now().Add(-2 * time.Hour)),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	token.Header["kid"] = f.key.ID
	payload, err := token.SigningString()
	if err != nil {
		t.Fatalf("SigningString: %v", err)
	}
	signed, err := testVault.SignToken([]byte(payload), f.kp)
	if err != nil {
		t.Fatalf("SignToken: %v", err)
	}
	return signed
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

func appendedTargets(entries []models.BlacklistEntry) []string {
	targets := make([]string, 0, len(entries))
	for _, e := range entries {
		targets = append(targets, e.Target)
	}
	return targets
}

func hasTarget(entries []models.BlacklistEntry, target string) bool {
	for _, e := range entries {
		if e.Target == target {
			return true
		}
	}
	return false
}

// ── Verify ───────────────────────────────────────────────────────────────

func TestVerifyValidToken(t *testing.T) {
	f := newFixture(t)
	out := f.mint(t)

	claims := &models.AccessClaims{}
	err := f.mgr.Verify(context.Background(), out.AccessToken, claims)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if claims.Sub.ID != f.actor.ID {
		t.Fatalf("claims must be populated from the token, got %v", claims.Sub.ID)
	}
}

func TestVerifyRejectsBlacklistedToken(t *testing.T) {
	f := newFixture(t)
	out := f.mint(t)
	f.revoked[openAccess(t, out.AccessToken).ID] = true

	err := f.mgr.Verify(context.Background(), out.AccessToken, &models.AccessClaims{})
	if !errors.Is(err, errs.ErrTokenRevoked) {
		t.Fatalf("want unauthorized for a revoked token, got %v", err)
	}
}

func TestVerifyRejectsBadSignature(t *testing.T) {
	f := newFixture(t)
	out := f.mint(t)
	tampered := out.AccessToken[:len(out.AccessToken)-2] + "xx"

	err := f.mgr.Verify(context.Background(), tampered, &models.AccessClaims{})
	if !errors.Is(err, errs.ErrInvalidToken) {
		t.Fatalf("want unauthorized for a tampered token, got %v", err)
	}
}

func TestVerifyMissingKid(t *testing.T) {
	f := newFixture(t)

	err := f.mgr.Verify(context.Background(), f.signAccess(t, true), &models.AccessClaims{})
	if !errors.Is(err, errs.ErrMissingKID) {
		t.Fatalf("want unauthorized for a kid-less token, got %v", err)
	}
}

func TestVerifyRejectsRevokedSigningKey(t *testing.T) {
	f := newFixture(t)
	revoked := f.key
	revoked.Status = models.CryptoKeyStatusRevoked
	f.stubKey(&revoked)

	err := f.mgr.Verify(context.Background(), f.signAccess(t, false), &models.AccessClaims{})
	if !errors.Is(err, errs.ErrSigningKeyRevoked) {
		t.Fatalf("want unauthorized for a revoked signing key, got %v", err)
	}
}

func TestVerifyRejectsRetiredSigningKey(t *testing.T) {
	f := newFixture(t)
	retired := f.key
	retired.Status = models.CryptoKeyStatusRetired
	f.stubKey(&retired)

	err := f.mgr.Verify(context.Background(), f.signAccess(t, false), &models.AccessClaims{})
	if !errors.Is(err, errs.ErrSigningKeyRetired) {
		t.Fatalf("want unauthorized for a retired signing key, got %v", err)
	}
}

func TestVerifyAcceptsRetiringSigningKey(t *testing.T) {
	f := newFixture(t)
	retiring := f.key
	retiring.Status = models.CryptoKeyStatusRetiring
	f.stubKey(&retiring)

	err := f.mgr.Verify(context.Background(), f.signAccess(t, false), &models.AccessClaims{})
	if err != nil {
		t.Fatalf("want a retiring signing key to still verify (tokens in flight), got %v", err)
	}
}

func TestVerifyOutdatedKey(t *testing.T) {
	f := newFixture(t)
	f.stubKeyNotFound()

	err := f.mgr.Verify(context.Background(), f.signAccess(t, false), &models.AccessClaims{})
	if !errors.Is(err, errs.ErrOutdatedToken) {
		t.Fatalf("want unauthorized for an outdated key, got %v", err)
	}
}

func TestVerifyRejectsRefreshTokenAsAccess(t *testing.T) {
	f := newFixture(t)
	out := f.mint(t)

	err := f.mgr.Verify(context.Background(), out.RefreshToken, &models.AccessClaims{})
	if !errors.Is(err, errs.ErrInvalidToken) {
		t.Fatalf("want invalid token for a refresh token used as an access token, got %v", err)
	}
}

func TestVerifyAcceptsEachKindForItsOwnUse(t *testing.T) {
	f := newFixture(t)
	out := f.mint(t)

	err := f.mgr.Verify(context.Background(), out.AccessToken, &models.AccessClaims{})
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
	out := f.mint(t)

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
	out := f.mint(t)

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

	platform := openAccess(t, f.mint(t).AccessToken)
	if len(platform.Audience) != 1 || platform.Audience[0] != testIssuer || platform.Sub.Domain != nil {
		t.Fatalf("platform token: aud=%v domain=%v; want the issuer and no domain", platform.Audience, platform.Sub.Domain)
	}

	projectID := uuid.New()
	f.actor.ProjectID = &projectID
	domain := "payssage.trieoh.com"
	project := &models.Project{ID: projectID, Domain: &domain}
	mock.When(f.projects.GetByID(mock.AnyContext(), mock.Equal(projectID))).ThenReturn(project, nil)

	unverified := openAccess(t, f.mint(t).AccessToken)
	if len(unverified.Audience) != 1 || unverified.Audience[0] != projectID.String() || unverified.Sub.Domain != nil {
		t.Fatalf("unverified project token: aud=%v domain=%v; want the project id and no domain", unverified.Audience, unverified.Sub.Domain)
	}

	now := new(time.Now())
	project.DomainVerifiedAt = now
	verified := openAccess(t, f.mint(t).AccessToken)
	if verified.Sub.Domain == nil || *verified.Sub.Domain != domain || verified.Issuer != testIssuer {
		t.Fatalf("verified project token: domain=%v iss=%q; want %q and the issuer", verified.Sub.Domain, verified.Issuer, domain)
	}
}

// ── Rotate ───────────────────────────────────────────────────────────────

func TestRotateBlacklistsOldPairAndMintsNew(t *testing.T) {
	f := newFixture(t)
	old := f.mint(t)
	oldAccessJTI := openAccess(t, old.AccessToken).ID
	oldRefreshJTI := openRefresh(t, old.RefreshToken).ID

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

	if !hasTarget(f.appended, oldRefreshJTI) || !hasTarget(f.appended, oldAccessJTI) {
		t.Fatalf("rotation must blacklist the old refresh and the access token it anchors, got %v", appendedTargets(f.appended))
	}
	for _, e := range f.appended {
		if e.Reason == nil || *e.Reason != "refresh" {
			t.Fatalf("rotation entries must carry reason %q, got %v", "refresh", e.Reason)
		}
		if e.CreatedByActorID == nil || *e.CreatedByActorID != f.actor.ID {
			t.Fatalf("rotation entries must be stamped with the actor, got %v", e.CreatedByActorID)
		}
	}
}

func TestRotateRejectsBlacklistedRefresh(t *testing.T) {
	f := newFixture(t)
	old := f.mint(t)
	f.revoked[openRefresh(t, old.RefreshToken).ID] = true

	_, _, err := f.mgr.Rotate(context.Background(), old.RefreshToken)
	if !errors.Is(err, errs.ErrTokenRevoked) {
		t.Fatalf("want unauthorized for a revoked refresh token, got %v", err)
	}
}

func TestRotateRejectsAccessToken(t *testing.T) {
	f := newFixture(t)
	old := f.mint(t)

	_, _, err := f.mgr.Rotate(context.Background(), old.AccessToken)
	if !errors.Is(err, errs.ErrInvalidToken) {
		t.Fatalf("want invalid token for an access token used to refresh, got %v", err)
	}
	if len(f.appended) != 0 {
		t.Fatalf("a refused rotation must blacklist nothing, got %v", appendedTargets(f.appended))
	}
}

func TestRotateRejectsGarbageRefresh(t *testing.T) {
	f := newFixture(t)

	_, _, err := f.mgr.Rotate(context.Background(), "garbage")
	if err == nil {
		t.Fatal("want an error for a garbage refresh token")
	}
}

func TestRotateRejectsExpiredRefresh(t *testing.T) {
	f := newFixture(t)

	_, _, err := f.mgr.Rotate(context.Background(), f.mintExpiredRefresh(t))
	if !errors.Is(err, errs.ErrTokenExpired) {
		t.Fatalf("want token expired for an expired refresh token, got %v", err)
	}
}

// A key is retired only after every token it signed has expired, so an
// expired token signed by one answers "expired", not "key retired".
func TestRotateCallsAnExpiredRefreshUnderARetiredKeyExpired(t *testing.T) {
	f := newFixture(t)
	retired := f.key
	retired.Status = models.CryptoKeyStatusRetired
	f.stubKey(&retired)

	_, _, err := f.mgr.Rotate(context.Background(), f.mintExpiredRefresh(t))
	if !errors.Is(err, errs.ErrTokenExpired) {
		t.Fatalf("want token expired, got %v", err)
	}
}

func TestRotateFailsClosedOnAppendError(t *testing.T) {
	f := newFixture(t)
	old := f.mint(t)
	f.appendErr = errors.New("blacklist down")

	_, _, err := f.mgr.Rotate(context.Background(), old.RefreshToken)
	if err == nil {
		t.Fatal("rotation must fail when the old pair cannot be blacklisted")
	}
	if f.appendCalls < 1 {
		t.Fatal("expected the blacklist append to be attempted before the failure")
	}
}

// ── Revoke ───────────────────────────────────────────────────────────────

func TestRevokeBlacklistsTheAccessTokenForTheSessionLifetime(t *testing.T) {
	f := newFixture(t)
	pair := f.mint(t)

	err := f.mgr.Revoke(context.Background(), pair.AccessToken)
	if err != nil {
		t.Fatalf("Revoke: %v", err)
	}

	access := openAccess(t, pair.AccessToken)
	if len(f.appended) != 1 || f.appended[0].Target != access.ID {
		t.Fatalf("logout must blacklist the access token alone, got %v", appendedTargets(f.appended))
	}
	e := f.appended[0]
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
	if len(f.appended) != 0 {
		t.Fatal("an invalid access token must not blacklist anything")
	}
}

func TestRevokeFailsClosedOnAppendError(t *testing.T) {
	f := newFixture(t)
	pair := f.mint(t)
	f.appendErr = errors.New("blacklist down")

	err := f.mgr.Revoke(context.Background(), pair.AccessToken)
	if err == nil {
		t.Fatal("logout must fail when the access token cannot be blacklisted")
	}
}

// ── Concurrent rotation and ended sessions ───────────────────────────────

func TestRotateRefusesARefreshTokenAnotherRotationClaimed(t *testing.T) {
	f := newFixture(t)
	old := f.mint(t)
	// A rotation running at the same moment added its entries first, after
	// this one's Verify had already passed: the refresh token's and, in the
	// same transaction, the access token's it anchors.
	claims := openRefresh(t, old.RefreshToken)
	f.appended = append(f.appended,
		models.BlacklistEntry{Target: claims.ID},
		models.BlacklistEntry{Target: claims.Sub.AccessJTI.String()})

	_, _, err := f.mgr.Rotate(context.Background(), old.RefreshToken)
	if !errors.Is(err, errs.ErrTokenRevoked) {
		t.Fatalf("want token revoked when another rotation claimed the refresh token, got %v", err)
	}
}

func TestEndSessionsRefusesTokensSignedBefore(t *testing.T) {
	f := newFixture(t)
	old := f.mint(t)

	f.now = f.now.Add(time.Minute)
	err := f.mgr.EndSessions(context.Background(), &f.actor, "password_reset")
	if err != nil {
		t.Fatalf("EndSessions: %v", err)
	}

	err = f.mgr.Verify(context.Background(), old.AccessToken, &models.AccessClaims{})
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
	err := f.mgr.EndSessions(context.Background(), &f.actor, "password_reset")
	if err != nil {
		t.Fatalf("EndSessions: %v", err)
	}

	// A login in the reset's own second is refused: nothing minted in that
	// second survives. One in the next second works.
	same := f.mint(t)
	err = f.mgr.Verify(context.Background(), same.AccessToken, &models.AccessClaims{})
	if !errors.Is(err, errs.ErrTokenRevoked) {
		t.Fatalf("want a token minted in the reset's second refused, got %v", err)
	}
	f.now = f.now.Truncate(time.Second).Add(time.Second)
	fresh := f.mint(t)
	err = f.mgr.Verify(context.Background(), fresh.AccessToken, &models.AccessClaims{})
	if err != nil {
		t.Fatalf("want a token minted after the cutoff's second to verify, got %v", err)
	}
}

func TestVerifyCachesSigningKeyAndRespectsTTLAndInvalidation(t *testing.T) {
	f := newFixture(t)
	pair := f.mint(t)

	// Multiple verifications within the cache TTL hit CryptoKeysRepo.GetByID once.
	for range 5 {
		err := f.mgr.Verify(context.Background(), pair.AccessToken, &models.AccessClaims{})
		if err != nil {
			t.Fatalf("Verify: %v", err)
		}
	}
	_, _ = mock.Verify(f.keys, mock.Times(1)).GetByID(mock.AnyContext(), mock.Equal(f.key.ID))

	// Advancing past TTL triggers a fresh lookup.
	f.now = f.now.Add(defaultKeyCacheTTL + time.Second)
	err := f.mgr.Verify(context.Background(), pair.AccessToken, &models.AccessClaims{})
	if err != nil {
		t.Fatalf("Verify after TTL: %v", err)
	}
	_, _ = mock.Verify(f.keys, mock.Times(2)).GetByID(mock.AnyContext(), mock.Equal(f.key.ID))

	// Explicit invalidation forces immediate re-read (e.g. after rotation/revocation).
	revoked := f.key
	revoked.Status = models.CryptoKeyStatusRevoked
	f.resolvedKey = revoked
	f.mgr.InvalidateKeyCache()

	err = f.mgr.Verify(context.Background(), pair.AccessToken, &models.AccessClaims{})
	if !errors.Is(err, errs.ErrSigningKeyRevoked) {
		t.Fatalf("want ErrSigningKeyRevoked after invalidation, got %v", err)
	}
	_, _ = mock.Verify(f.keys, mock.Times(3)).GetByID(mock.AnyContext(), mock.Equal(f.key.ID))
}
