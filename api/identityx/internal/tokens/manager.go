// Package tokens owns the token lifecycle for IdentityX: opening,
// verifying, minting, rotating, and revoking signed tokens at one
// interface. The auth middleware (verify), login and OAuth callback
// (mint), refresh (rotate), and logout (revoke) cross the same seam, so
// key resolution, blacklist shaping, and entry reasons live in one module
// instead of being re-derived per caller.
package tokens

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/models"
	"IdentityX/ports"
	"lib/crypto"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/telemetry"

	"github.com/golang-jwt/jwt/v5"
)

// Config carries the token-policy knobs the Manager needs. Resolved once
// at construction (wire time), not read from the environment per call.
type Config struct {
	Issuer     string
	AccessTTL  time.Duration
	RefreshTTL time.Duration
	Vault      *crypto.Vault // opens the signing keys
}

// Option configures a Manager at construction.
type Option func(*Manager)

// WithClock overrides the Manager's clock, so tests can pin exact token
// lifetimes instead of asserting "non-empty and different".
func WithClock(now func() time.Time) Option {
	return func(m *Manager) { m.now = now }
}

// KeyEnsurer rotates a scope's keys on demand: the key lifecycle module.
type KeyEnsurer interface {
	Ensure(ctx context.Context, scope *uuid.UUID) error
}

// WithKeys lets Mint rotate a scope whose active signing key has expired
// before signing with it.
func WithKeys(k KeyEnsurer) Option {
	return func(m *Manager) { m.keys = k }
}

// WithTx runs Rotate's writes in one transaction, so a failure part way
// leaves the old pair as it was. Without it, writes run on their own.
func WithTx(tx database.TxRunner) Option {
	return func(m *Manager) { m.tx = tx }
}

// LegalDeadlines says when the first legal document an actor hasn't accepted
// takes effect, nil when there is none.
type LegalDeadlines interface {
	AcceptanceDue(ctx context.Context, actor *models.Actor) (*time.Time, error)
}

// WithLegalDeadlines stamps access tokens with the legal_acceptance_due claim
// (ADR-0031). Without it, no token carries one.
func WithLegalDeadlines(l LegalDeadlines) Option {
	return func(m *Manager) { m.legal = l }
}

// SessionGate refuses a session to an account whose project is closed to
// sign-ins (internal/sessiongate).
type SessionGate interface {
	CheckSession(ctx context.Context, actor *models.Actor) error
}

// WithSessionGate makes Mint ask the gate first, so no way to start or renew
// a session gets around it. A login asks it earlier too, before it changes
// the account.
func WithSessionGate(g SessionGate) Option {
	return func(m *Manager) { m.gate = g }
}

// defaultKeyCacheTTL matches the edge JWKS cache window: signing keys only
// change on rotation/retirement (which immediately calls InvalidateKeyCache),
// and the TTL caps staleness if a key is mutated out-of-band.
const defaultKeyCacheTTL = 5 * time.Minute

type cachedSigningKey struct {
	pubKey    ed25519.PublicKey
	expiresAt time.Time
}

// WithKeyCacheTTL overrides how long resolved signing keys stay cached in
// memory. A non-positive duration disables the cache.
func WithKeyCacheTTL(ttl time.Duration) Option {
	return func(m *Manager) { m.keyCacheTTL = ttl }
}

// Manager owns the token lifecycle. Rotation and revocation are
// fail-closed: if a blacklist append fails, the operation errors instead
// of reporting success while the old pair stays alive.
type Manager struct {
	cryptoKeys  ports.CryptoKeysRepo
	blacklist   ports.BlacklistRepo
	actors      ports.ActorRepo
	projects    ports.ProjectRepo
	cfg         Config
	now         func() time.Time
	tx          database.TxRunner
	keys        KeyEnsurer
	legal       LegalDeadlines
	gate        SessionGate
	keyCacheTTL time.Duration
	keyCacheMu  sync.RWMutex
	keyCache    map[uuid.UUID]cachedSigningKey
}

func NewManager(cryptoKeys ports.CryptoKeysRepo, blacklist ports.BlacklistRepo, actors ports.ActorRepo, projects ports.ProjectRepo, cfg Config, opts ...Option) *Manager {
	m := &Manager{
		cryptoKeys:  cryptoKeys,
		blacklist:   blacklist,
		actors:      actors,
		projects:    projects,
		cfg:         cfg,
		now:         time.Now,
		tx:          database.NoTx{},
		keyCacheTTL: defaultKeyCacheTTL,
		keyCache:    make(map[uuid.UUID]cachedSigningKey),
	}
	for _, o := range opts {
		o(m)
	}
	return m
}

// InvalidateKeyCache clears cached signing keys so subsequent verifications
// re-read key status from the database. Call whenever keys rotate or retire.
func (m *Manager) InvalidateKeyCache() {
	m.keyCacheMu.Lock()
	clear(m.keyCache)
	m.keyCacheMu.Unlock()
}

// verifyParser is immutable and safe for concurrent use across Verify calls.
var verifyParser = jwt.NewParser(
	jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}),
	jwt.WithoutClaimsValidation(),
)

// Verify opens tokenStr, resolves the signing key by kid (revoked keys are
// rejected), verifies the signature, and rejects blacklisted tokens and
// tokens signed before their actor's sessions were ended. The parsed
// claims are populated into claims.
//
// Parsing, expiry check, key resolution, signature verification, and kind
// validation happen in a single jwt.Parser pass so the JWT payload is only
// decoded once per request.
func (m *Manager) Verify(ctx context.Context, tokenStr string, claims jwt.Claims) error {
	wrapped := &verifyClaims{Claims: claims}
	var keyFuncErr error

	token, err := verifyParser.ParseWithClaims(tokenStr, wrapped, func(t *jwt.Token) (any, error) {
		shapeErr := requireShape(claims)
		if shapeErr != nil {
			keyFuncErr = shapeErr
			return nil, shapeErr
		}

		// Expiry first: a key is retired one RefreshTTL after rotation, so every
		// token it signed has expired by then, and "expired" is the answer that
		// tells the caller what happened. Reading exp before the signature only
		// picks which refusal a forged token gets; it never accepts one.
		exp, _ := claims.GetExpirationTime() // requireShape checked it
		if !m.now().Before(exp.Time) {
			keyFuncErr = errs.ErrTokenExpired
			return nil, errs.ErrTokenExpired
		}

		pubKey, kErr := m.keyForToken(ctx, t)
		if kErr != nil {
			keyFuncErr = kErr
			return nil, kErr
		}
		return pubKey, nil
	})
	if err != nil {
		if keyFuncErr != nil {
			return keyFuncErr
		}
		return fmt.Errorf("%w: %w", errs.ErrInvalidToken, err)
	}
	if !token.Valid {
		return errs.ErrInvalidToken
	}

	err = checkKind(wrapped.isRefresh, claims)
	if err != nil {
		return err
	}

	return m.ensureNotRevoked(ctx, claims)
}

// requireShape refuses a token missing a claim the lifecycle reads: exp
// (or it never expires), iat (or a reset cannot end it) and jti (or it
// cannot be revoked). Mint always sets all three, so only a token signed
// some other way lacks one; it is refused, never repaired.
func requireShape(claims jwt.Claims) error {
	exp, err := claims.GetExpirationTime()
	if err != nil || exp == nil {
		return fmt.Errorf("%w: no expiry", errs.ErrInvalidToken)
	}
	iat, err := claims.GetIssuedAt()
	if err != nil || iat == nil {
		return fmt.Errorf("%w: no issue time", errs.ErrInvalidToken)
	}
	if tokenJTI(claims) == "" {
		return fmt.Errorf("%w: no id", errs.ErrInvalidToken)
	}
	return nil
}

// accessJTIToken is the JSON key that distinguishes a refresh token from an
// access token during single-pass unmarshaling.
var accessJTIToken = []byte(`"access_jti"`)

// verifyClaims wraps the caller's jwt.Claims so a single jwt.ParseWithClaims
// pass populates claims and records whether subject.access_jti was present.
type verifyClaims struct {
	jwt.Claims

	isRefresh bool
}

func (v *verifyClaims) UnmarshalJSON(data []byte) error {
	err := json.Unmarshal(data, v.Claims)
	if err != nil {
		return err
	}
	if bytes.Contains(data, accessJTIToken) {
		var probe struct {
			Sub struct {
				AccessJTI *string `json:"access_jti"`
			} `json:"subject"`
		}
		err = json.Unmarshal(data, &probe)
		if err != nil {
			return err
		}
		v.isRefresh = probe.Sub.AccessJTI != nil
	}
	return nil
}

// checkKind rejects a refresh token presented where an access token is
// expected, and the other way round. Call it only on a verified token.
func checkKind(isRefresh bool, claims jwt.Claims) error {
	switch claims.(type) {
	case *models.AccessClaims:
		if isRefresh {
			return fmt.Errorf("%w: a refresh token is not an access token", errs.ErrInvalidToken)
		}
	case *models.RefreshClaims:
		if !isRefresh {
			return fmt.Errorf("%w: an access token is not a refresh token", errs.ErrInvalidToken)
		}
	}
	return nil
}

// Mint signs a fresh access/refresh pair for the actor with the active
// signing key of the actor's scope. The refresh token carries the access
// token's jti so a later rotation can revoke the access token along with
// the refresh token that anchors it.
func (m *Manager) Mint(ctx context.Context, actor *models.Actor) (*models.UserTokensOutput, error) {
	ctx, span := telemetry.StartSpan(ctx, "tokens.Mint")
	defer span.End()

	if m.gate != nil {
		err := m.gate.CheckSession(ctx, actor)
		if err != nil {
			return nil, err
		}
	}

	now := m.now()
	activeKeyPair, err := m.signingKey(ctx, actor.ProjectID, now)
	if err != nil {
		return nil, err
	}

	accessJTI := uuid.New()
	refreshJTI := uuid.New()
	accessExpiresAt := now.Add(m.cfg.AccessTTL)
	refreshExpiresAt := now.Add(m.cfg.RefreshTTL)

	domain, err := m.verifiedDomain(ctx, actor)
	if err != nil {
		return nil, err
	}

	legalDue, err := m.legalDue(ctx, actor)
	if err != nil {
		return nil, err
	}

	accessPayload, err := m.newAccessToken(*actor, domain, legalDue, accessJTI, activeKeyPair.ID, accessExpiresAt, now)
	if err != nil {
		return nil, err
	}
	refreshPayload, err := m.newRefreshToken(actor, refreshJTI, accessJTI, activeKeyPair.ID, refreshExpiresAt, now)
	if err != nil {
		return nil, err
	}

	kp := activeKeyPair.ToKeyPair()
	accessToken, err := m.cfg.Vault.SignToken(accessPayload, kp)
	if err != nil {
		return nil, err
	}
	refreshToken, err := m.cfg.Vault.SignToken(refreshPayload, kp)
	if err != nil {
		return nil, err
	}

	return &models.UserTokensOutput{
		AccessToken:      accessToken,
		RefreshToken:     refreshToken,
		AccessExpiresAt:  accessExpiresAt,
		RefreshExpiresAt: refreshExpiresAt,
		Domain:           m.cfg.Issuer,
		HasPassword:      actor.PasswordHash != nil,
	}, nil
}

// errExpiredSigningKey refuses to sign with a key past its lifetime. It is
// unmapped on purpose: the caller gets a 500 and the cause is logged as an
// error, so a stopped rotation worker is loud, not silent.
var errExpiredSigningKey = errors.New("the scope's signing key has expired and could not be rotated")

// signingKey is the scope's active signing key. A key past expires_at (the
// rotation worker has not run) is rotated on demand first; if that fails,
// or no key lifecycle is wired, nothing is signed.
func (m *Manager) signingKey(ctx context.Context, scope *uuid.UUID, now time.Time) (*models.CryptoKey, error) {
	key, err := m.cryptoKeys.GetActive(ctx, models.SigningCryptoKeyType, scope)
	if err != nil || !keyExpired(key, now) {
		return key, err
	}
	if m.keys == nil {
		return nil, fmt.Errorf("%w: key %s expired at %s", errExpiredSigningKey, key.ID, key.ExpiresAt)
	}
	err = m.keys.Ensure(ctx, scope)
	if err != nil {
		return nil, fmt.Errorf("%w: key %s expired at %s: %w", errExpiredSigningKey, key.ID, key.ExpiresAt, err)
	}
	// Ensure rotates every expired key, so the scope's active key is fresh.
	return m.cryptoKeys.GetActive(ctx, models.SigningCryptoKeyType, scope)
}

func keyExpired(key *models.CryptoKey, now time.Time) bool {
	return key.ExpiresAt != nil && !now.Before(*key.ExpiresAt)
}

// Rotate redeems a refresh token for a fresh pair: it verifies the old
// refresh token, blacklists it and the access token it anchors (the jti
// linkage), re-reads the actor, and mints a new pair, in one transaction
// (see WithTx). Fail-closed: if any of it fails, the transaction rolls
// back, the old pair survives, and the rotation errors instead of minting
// on top of it. Blacklisting the access token it anchors is the claim on
// the session: of two rotations of the same token, or a rotation and a
// logout, only the one that adds that entry goes on, and the other answers
// token-revoked.
func (m *Manager) Rotate(ctx context.Context, refreshToken string) (*models.Actor, *models.UserTokensOutput, error) {
	ctx, span := telemetry.StartSpan(ctx, "tokens.Rotate")
	defer span.End()

	refreshClaims := &models.RefreshClaims{}
	err := m.Verify(ctx, refreshToken, refreshClaims)
	if err != nil {
		return nil, nil, err
	}

	var actor *models.Actor
	var tokens *models.UserTokensOutput
	err = m.tx.WithinTx(ctx, func(ctx context.Context) error {
		_, err := m.blacklist.Append(ctx, m.tokenEntry(refreshClaims, refreshClaims.ID, "refresh"))
		if err != nil {
			return err
		}
		// The access token's entry is the claim on the session: a rival
		// rotation adds it in the same transaction as the refresh token's,
		// and a logout adds it alone, so either one got here first when it
		// is already there.
		claimed, err := m.blacklist.Append(ctx, m.tokenEntry(refreshClaims, refreshClaims.Sub.AccessJTI.String(), "refresh"))
		if err != nil {
			return err
		}
		if !claimed {
			return errs.ErrTokenRevoked
		}

		actor, err = m.actors.GetByID(ctx, refreshClaims.Sub.ID)
		if err != nil {
			return err
		}
		tokens, err = m.Mint(ctx, actor)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return actor, tokens, nil
}

// Revoke ends the session the access token belongs to: it blacklists the
// access token, and with it the refresh token minted alongside, which
// carries the access token's jti and is refused while that jti is
// blacklisted (see Verify). The entry therefore lives for a refresh token
// lifetime, not the access token's. The access token is opened without
// verifying: the auth middleware already verified it, and its signing key
// must still be known. Fail-closed: a blacklist append that fails surfaces
// as an error rather than a silent "logged out".
func (m *Manager) Revoke(ctx context.Context, accessToken string) error {
	ctx, span := telemetry.StartSpan(ctx, "tokens.Revoke")
	defer span.End()

	accessClaims := &models.AccessClaims{}
	token, err := crypto.OpenUnverified(accessToken, accessClaims)
	if err != nil || requireShape(accessClaims) != nil {
		return errs.ErrInvalidAccessToken
	}
	_, err = m.keyForToken(ctx, token)
	if err != nil {
		return err
	}

	entry := m.tokenEntry(accessClaims, accessClaims.ID, "logout")
	sessionEnd := accessClaims.IssuedAt.Add(m.cfg.RefreshTTL)
	entry.ExpiresAt = &sessionEnd
	_, err = m.blacklist.Append(ctx, entry)
	return err
}

// EndSessions ends every session the actor has: every token signed for it
// before now stops verifying, while tokens minted afterwards work. One
// actor entry does it, kept for a refresh token lifetime, after which every
// token it covers has expired. Calling it again restarts the entry.
func (m *Manager) EndSessions(ctx context.Context, actor *models.Actor, reason string) error {
	expires := m.now().Add(m.cfg.RefreshTTL)
	return m.blacklist.Put(ctx, models.BlacklistEntry{
		CreatedByActorID: &actor.ID,
		ProjectID:        actor.ProjectID,
		Type:             models.BlacklistEntryTypeActor,
		Target:           actor.ID.String(),
		Reason:           &reason,
		ExpiresAt:        &expires,
	})
}

// CheckSessionsNotEnded refuses a proof of the account from before its
// sessions were last ended, for a token this manager didn't sign. A ban of
// the account refuses it too, but not one of its project.
func (m *Manager) CheckSessionsNotEnded(ctx context.Context, actorID uuid.UUID, provenAt time.Time) error {
	return m.checkRevoked(ctx, nil, actorID, provenAt)
}

// MintAfterSessionEnd mints a pair for an actor whose sessions EndSessions
// just ended. The actor cutoff rejects every token issued in its second
// (iat holds whole seconds), so it first waits for the next second: the
// new pair is accepted while every earlier token stays revoked. The wait is
// under a second and only on the rare paths that end and resume sessions
// in one request.
func (m *Manager) MintAfterSessionEnd(ctx context.Context, actor *models.Actor) (*models.UserTokensOutput, error) {
	wait := time.Until(time.Now().Truncate(time.Second).Add(time.Second))
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
	}
	return m.Mint(ctx, actor)
}

// ensureNotRevoked checks token revocation (jti, and access_jti for refresh
// tokens), actor-wide session cutoffs (EndSessions) and bans in a single
// database query. iat holds whole seconds, so the actor cutoff is rounded up: every
// token signed in the cutoff's second is rejected, even a login right after
// the reset, which must sign in again a second later.
func (m *Manager) ensureNotRevoked(ctx context.Context, claims jwt.Claims) error {
	actorID, issuedAt := tokenSubject(claims)
	var tokenTargets []string
	if rc, ok := claims.(*models.RefreshClaims); ok {
		tokenTargets = []string{rc.ID, rc.Sub.AccessJTI.String()}
	} else {
		tokenTargets = []string{tokenJTI(claims)}
	}

	return m.checkRevoked(ctx, tokenTargets, actorID, issuedAt)
}

func (m *Manager) checkRevoked(ctx context.Context, tokenTargets []string, actorID uuid.UUID, issuedAt time.Time) error {
	actorTarget := actorID.String()
	entries, err := m.blacklist.ListActiveForVerify(ctx, tokenTargets, actorTarget)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		switch entry.Type {
		case models.BlacklistEntryTypeToken:
			if slices.Contains(tokenTargets, entry.Target) {
				return errs.ErrTokenRevoked
			}
		case models.BlacklistEntryTypeProject:
			// The users of a banned project may still take their data and
			// leave, so this only ends sessions.
			if tokenTargets == nil {
				continue
			}
			fallthrough
		case models.BlacklistEntryTypeActor:
			if entry.Target == actorTarget && !issuedAt.After(entry.CreatedAt.Truncate(time.Second)) {
				return errs.ErrTokenRevoked
			}
		}
	}
	return nil
}

// JWKS publishes the public signing keys of a scope, the keys of a JWKS
// document, so clients can verify tokens without holding keys themselves. A missing
// project surfaces as not found.
func (m *Manager) JWKS(ctx context.Context, projectID *uuid.UUID) ([]map[string]any, error) {
	ctx, span := telemetry.StartSpan(ctx, "tokens.JWKS")
	defer span.End()

	if projectID != nil {
		_, err := m.projects.GetByID(ctx, *projectID)
		if err != nil {
			return nil, err
		}
	}

	keys, err := m.cryptoKeys.GetActiveSigningKeys(ctx, projectID)
	if err != nil {
		return nil, err
	}

	jwks := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		jwk, err := crypto.PublicKeyToJWKS(k.ID.String(), k.PublicKey)
		if err != nil {
			telemetry.Log().WarnContext(ctx, "skipping malformed key", slog.String("key_id", k.ID.String()), telemetry.Err(err))
			continue
		}
		jwks = append(jwks, jwk)
	}

	return jwks, nil
}

// tokenEntry shapes the blacklist entry that revokes a token. The reason
// distinguishes rotation ("refresh") from logout ("logout").
func (m *Manager) tokenEntry(claims any, target, reason string) models.BlacklistEntry {
	switch c := claims.(type) {
	case *models.RefreshClaims:
		return models.BlacklistEntry{
			CreatedByActorID: &c.Sub.ID,
			ProjectID:        c.Sub.ProjectID,
			Type:             models.BlacklistEntryTypeToken,
			Target:           target,
			Reason:           &reason,
			ExpiresAt:        &c.ExpiresAt.Time,
		}
	case *models.AccessClaims:
		return models.BlacklistEntry{
			CreatedByActorID: &c.Sub.ID,
			ProjectID:        c.Sub.ProjectID,
			Type:             models.BlacklistEntryTypeToken,
			Target:           target,
			Reason:           &reason,
			ExpiresAt:        &c.ExpiresAt.Time,
		}
	default:
		return models.BlacklistEntry{}
	}
}

// keyForToken resolves the signing public key for an already-opened token,
// rejecting missing, revoked, and retired keys. Valid keys are cached in
// memory with their parsed Ed25519 key to avoid per-request DB lookups and
// PEM decoding.
func (m *Manager) keyForToken(ctx context.Context, token *jwt.Token) (ed25519.PublicKey, error) {
	kid, _ := token.Header["kid"].(string) // not a string: "", refused below
	if kid == "" {
		return nil, errs.ErrMissingKID
	}
	keyID, err := uuid.Parse(kid)
	if err != nil {
		return nil, errs.ErrInvalidKID
	}

	now := m.now()
	if m.keyCacheTTL > 0 {
		m.keyCacheMu.RLock()
		cached, ok := m.keyCache[keyID]
		m.keyCacheMu.RUnlock()
		if ok && now.Before(cached.expiresAt) {
			return cached.pubKey, nil
		}
	}

	key, err := m.cryptoKeys.GetByID(ctx, keyID)
	if errors.Is(err, database.ErrNotFound) {
		return nil, errs.ErrOutdatedToken
	}
	if err != nil {
		return nil, err
	}
	// Retired keys no longer verify: one RefreshTTL after rotation every
	// valid token signed by them has expired, so accepting them would only
	// widen the surface. Retiring keys still verify — tokens minted under
	// them are in flight until the grace period ends.
	switch key.Status {
	case "revoked":
		return nil, errs.ErrSigningKeyRevoked
	case "retired":
		return nil, errs.ErrSigningKeyRetired
	}

	pubKey, err := crypto.ParseEd25519PublicKey(key.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errs.ErrInvalidToken, err)
	}

	if m.keyCacheTTL > 0 {
		m.keyCacheMu.Lock()
		m.keyCache[keyID] = cachedSigningKey{
			pubKey:    pubKey,
			expiresAt: now.Add(m.keyCacheTTL),
		}
		m.keyCacheMu.Unlock()
	}
	return pubKey, nil
}

// tokenSubject extracts the actor id and iat from the two claim types
// IdentityX signs. Call it only on a token requireShape passed, so iat is
// there.
func tokenSubject(claims jwt.Claims) (uuid.UUID, time.Time) {
	var id uuid.UUID
	var issued *jwt.NumericDate
	switch c := claims.(type) {
	case *models.AccessClaims:
		id, issued = c.Sub.ID, c.IssuedAt
	case *models.RefreshClaims:
		id, issued = c.Sub.ID, c.IssuedAt
	}
	return id, issued.Time
}

// tokenJTI extracts the jti (RegisteredClaims.ID) from the two claim types
// IdentityX signs; the jwt.Claims interface does not expose it.
func tokenJTI(claims jwt.Claims) string {
	switch c := claims.(type) {
	case *models.AccessClaims:
		return c.ID
	case *models.RefreshClaims:
		return c.ID
	default:
		return ""
	}
}

// verifiedDomain is the domain the actor's project holds verified, nil for
// platform actors and projects without one.
func (m *Manager) verifiedDomain(ctx context.Context, actor *models.Actor) (*string, error) {
	if actor.ProjectID == nil {
		//nolint:nilnil // platform actors have no project, so no domain: a normal state
		return nil, nil
	}
	project, err := m.projects.GetByID(ctx, *actor.ProjectID)
	if err != nil {
		return nil, err
	}
	return project.VerifiedDomain(), nil
}

// legalDue is the actor's legal deadline, for its access token.
func (m *Manager) legalDue(ctx context.Context, actor *models.Actor) (*time.Time, error) {
	if m.legal == nil || actor.Type != models.HumanActorType {
		//nolint:nilnil // nothing is due: a normal state
		return nil, nil
	}
	due, err := m.legal.AcceptanceDue(ctx, actor)
	if err != nil || due == nil {
		return nil, err
	}
	return new(due.UTC().Truncate(time.Second)), nil
}

// audience is who a token is for: its project, or IdentityX itself for
// platform actors. It never changes for a project, unlike its domain, so
// apps can pin it in config.
func (m *Manager) audience(projectID *uuid.UUID) jwt.ClaimStrings {
	if projectID == nil {
		return jwt.ClaimStrings{m.cfg.Issuer}
	}
	return jwt.ClaimStrings{projectID.String()}
}

// newAccessToken builds the signing string (header.payload) of an access
// token for the actor, stamped with the given jti, kid, and lifetime.
func (m *Manager) newAccessToken(actor models.Actor, domain *string, legalDue *time.Time, jti, kid uuid.UUID, expiresAt, now time.Time) ([]byte, error) {
	claims := models.AccessClaims{
		Sub: models.AccessSub{
			ID:         actor.ID,
			ProjectID:  actor.ProjectID,
			Email:      actor.Email,
			Type:       actor.Type,
			VerifiedAt: actor.VerifiedAt,
			Domain:     domain,
			// A human with no password is held by the password-setup gate
			// until it sets one (ADR-0027).
			PasswordSetupRequired: actor.Type == models.HumanActorType && actor.PasswordHash == nil,
			LegalAcceptanceDue:    legalDue,
		},
		Audience:  m.audience(actor.ProjectID),
		ExpiresAt: jwt.NewNumericDate(expiresAt),
		Issuer:    m.cfg.Issuer,
		ID:        jti.String(),
		IssuedAt:  jwt.NewNumericDate(now),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	token.Header["kid"] = kid

	payload, err := token.SigningString()
	if err != nil {
		return nil, err
	}

	return []byte(payload), nil
}

// newRefreshToken builds the signing string of a refresh token anchored to
// the access token's jti, so rotation can revoke both with one claims set.
func (m *Manager) newRefreshToken(actor *models.Actor, jti, accessJTI, kid uuid.UUID, expiresAt, now time.Time) ([]byte, error) {
	claims := models.RefreshClaims{
		Sub: models.RefreshSub{
			ID:        actor.ID,
			ProjectID: actor.ProjectID,
			AccessJTI: accessJTI,
		},
		ExpiresAt: jwt.NewNumericDate(expiresAt),
		Issuer:    m.cfg.Issuer,
		ID:        jti.String(),
		IssuedAt:  jwt.NewNumericDate(now),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	token.Header["kid"] = kid

	payload, err := token.SigningString()
	if err != nil {
		return nil, err
	}

	return []byte(payload), nil
}
