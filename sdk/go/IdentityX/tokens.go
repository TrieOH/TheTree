package idx

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
	"resty.dev/v3"
)

type AccessSub struct {
	ID         uuid.UUID       `json:"id"`
	ProjectID  *uuid.UUID      `json:"project_id"`
	Email      *string         `json:"email"`
	Type       ActorType       `json:"type"`
	VerifiedAt *time.Time      `json:"verified_at"`
	Domain     *string         `json:"domain,omitempty"`
	Metadata   json.RawMessage `json:"metadata"`
	// PasswordSetupRequired is true for a person who had no password when
	// the token was signed: they only ever signed in with a provider.
	PasswordSetupRequired bool `json:"password_setup_required,omitempty"`
	// LegalAcceptanceDue is when a published version of the project's terms
	// or privacy policy that the person hasn't accepted takes effect. Nil
	// when there's nothing to accept.
	LegalAcceptanceDue *time.Time `json:"legal_acceptance_due,omitempty"`
}

type AccessClaims struct {
	jwt.RegisteredClaims

	Sub AccessSub `json:"subject"`
}

type RefreshSub struct {
	ID        uuid.UUID  `json:"id"`
	ProjectID *uuid.UUID `json:"project_id"`
	AccessJTI uuid.UUID  `json:"access_jti"`
}

type RefreshClaims struct {
	jwt.RegisteredClaims

	Sub RefreshSub `json:"subject"`
}

type JWK struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Alg string `json:"alg"`
	Use string `json:"use"`
	Kid string `json:"kid"`
}

type JWKS struct {
	Keys []JWK `json:"keys"`
}

type TokenService struct {
	client *Client
	// mu protects jwks, decodedKeys, and lastUpdated for brief in-memory reads
	// and pointer swaps; it is never held across network I/O.
	mu          sync.RWMutex
	jwks        *JWKS
	decodedKeys map[string]decodedJWK
	lastUpdated time.Time
	cacheTTL    time.Duration
	// refreshMu serializes outbound JWKS fetches without blocking readers.
	refreshMu sync.Mutex
	// unknownKeyMu protects lastUnknownKey, the last time a token's unknown
	// key made the JWKS be fetched again. That happens at most once every
	// unknownKeyCooldown.
	unknownKeyMu       sync.Mutex
	lastUnknownKey     time.Time
	unknownKeyCooldown time.Duration
}

type decodedJWK struct {
	pub ed25519.PublicKey
	err error
}

func (s *TokenService) GetJWKS(ctx context.Context, forceRefresh bool) (*JWKS, error) {
	if !forceRefresh {
		s.mu.RLock()
		cached := s.jwks
		lastUpdated := s.lastUpdated
		s.mu.RUnlock()

		if cached != nil && time.Since(lastUpdated) < s.cacheTTL {
			return cached, nil
		}
	}

	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()

	if !forceRefresh {
		s.mu.RLock()
		cached := s.jwks
		lastUpdated := s.lastUpdated
		s.mu.RUnlock()
		if cached != nil && time.Since(lastUpdated) < s.cacheTTL {
			return cached, nil
		}
	}

	var res JWKS
	req := s.client.http.R().SetContext(ctx).
		SetQueryParam("project_id", s.client.projectID.String()).
		SetResult(&res)
	err := s.client.send(req, http.MethodGet, "/.well-known/jwks.json")
	if err != nil {
		s.mu.RLock()
		fallback := s.jwks
		s.mu.RUnlock()
		if fallback != nil {
			return fallback, nil
		}
		return nil, err
	}

	decoded := make(map[string]decodedJWK, len(res.Keys))
	for _, k := range res.Keys {
		pub, decErr := s.decodeKey(k)
		decoded[k.Kid] = decodedJWK{pub: pub, err: decErr}
	}

	s.mu.Lock()
	s.jwks = &res
	s.decodedKeys = decoded
	s.lastUpdated = time.Now()
	s.mu.Unlock()
	return &res, nil
}

// ValidateToken parses and verifies the signature of a raw JWT string,
// returning the raw *jwt.Token. It checks the signature and the times, but
// not the issuer, the audience or the domain, and takes refresh tokens too.
// To authenticate a caller, use VerifyAccessToken.
func (s *TokenService) ValidateToken(ctx context.Context, tokenStr string) (*jwt.Token, error) {
	keyFunc := func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodEd25519); !ok {
			return nil, &InvalidTokenError{Cause: fmt.Errorf("unexpected signing method: %T", token.Method)}
		}

		kid, ok := token.Header["kid"].(string)
		if !ok || kid == "" {
			return nil, &InvalidTokenError{Cause: errors.New("missing kid header")}
		}

		return s.keyFor(ctx, kid)
	}

	token, err := jwt.Parse(tokenStr, keyFunc)
	if err != nil {
		return nil, &InvalidTokenError{Cause: err}
	}
	return token, nil
}

func (s *TokenService) decodeKey(key JWK) (ed25519.PublicKey, error) {
	if key.Kty != "OKP" || key.Crv != "Ed25519" {
		return nil, &UnsupportedKeyError{Kty: key.Kty, Crv: key.Crv}
	}

	pubBytes, err := base64.RawURLEncoding.DecodeString(key.X)
	if err != nil {
		return nil, &DecodeKeyError{Kid: key.Kid, Cause: err}
	}

	if len(pubBytes) != ed25519.PublicKeySize {
		return nil, &DecodeKeyError{
			Kid:   key.Kid,
			Cause: fmt.Errorf("invalid key size: %s bytes", strconv.Itoa(len(pubBytes))),
		}
	}

	return ed25519.PublicKey(pubBytes), nil
}

// accessVerifyParser is immutable and safe for concurrent use; VerifyAccessToken
// validates time claims itself via checkClaims so it returns typed errors.
var accessVerifyParser = jwt.NewParser(
	jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}),
	jwt.WithoutClaimsValidation(),
)

var accessJTIToken = []byte(`"access_jti"`)

type verifyAccessClaims struct {
	*AccessClaims

	isRefresh bool
}

func (v *verifyAccessClaims) UnmarshalJSON(data []byte) error {
	err := json.Unmarshal(data, v.AccessClaims)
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

// VerifyAccessToken fully validates a raw access token string: signature,
// expiry, nbf, issuer, audience and, when pinned, domain. Returns the parsed AccessClaims on success.
func (s *TokenService) VerifyAccessToken(ctx context.Context, tokenStr string) (*AccessClaims, error) {
	claims := &AccessClaims{}
	wrapped := &verifyAccessClaims{AccessClaims: claims}

	keyFunc := func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodEd25519); !ok {
			return nil, &InvalidTokenError{Cause: fmt.Errorf("unexpected signing method: %T", token.Method)}
		}
		kid, ok := token.Header["kid"].(string)
		if !ok || kid == "" {
			return nil, &InvalidTokenError{Cause: errors.New("missing kid header")}
		}
		return s.keyFor(ctx, kid)
	}

	token, err := accessVerifyParser.ParseWithClaims(tokenStr, wrapped, keyFunc)
	if err != nil {
		return nil, &InvalidTokenError{Cause: err}
	}
	if !token.Valid {
		return nil, &InvalidTokenError{}
	}

	err = s.checkClaims(claims)
	if err != nil {
		return nil, err
	}

	if wrapped.isRefresh {
		return nil, &InvalidTokenError{Cause: errors.New("a refresh token is not an access token")}
	}

	return claims, nil
}

// Introspect asks IdentityX who an access token belongs to. Unlike
// VerifyAccessToken it knows about logouts, password resets and bans, which
// make it fail with a 401 (see IsUnauthorized). It costs a request, so keep it
// for the operations that can't wait for the token to expire.
func (s *TokenService) Introspect(ctx context.Context, accessToken string) (*Identity, error) {
	return s.introspect(s.client.asCaller.R().SetContext(ctx).SetAuthToken(accessToken))
}

// IntrospectAPIKey asks IdentityX who an API key belongs to. An unknown or
// revoked key fails with a 401 (see IsUnauthorized), and so does one of
// another project, which IdentityX itself takes.
func (s *TokenService) IntrospectAPIKey(ctx context.Context, apiKey string) (*Identity, error) {
	ident, err := s.introspect(s.client.asCaller.R().SetContext(ctx).SetHeader("X-API-Key", apiKey))
	if err != nil {
		return nil, err
	}
	if ident.Sub.ProjectID == nil || *ident.Sub.ProjectID != s.client.projectID {
		return nil, &APIError{
			StatusCode: http.StatusUnauthorized, Type: "invalid-api-key", Title: "Invalid API Key",
			Message: "the API key isn't one of this project",
		}
	}
	return ident, nil
}

func (s *TokenService) introspect(req *resty.Request) (*Identity, error) {
	var res Identity
	err := s.client.send(req.SetResult(&res), http.MethodGet, "/auth/introspect")
	if err != nil {
		return nil, err
	}
	res.PasswordSetupRequired = !res.HasPassword && res.isPerson()
	return &res, nil
}

// keyFor returns the pre-decoded public key for kid from the cached JWKS. A
// kid it doesn't have may be a new key, so the JWKS is fetched again, within
// the cooldown.
func (s *TokenService) keyFor(ctx context.Context, kid string) (any, error) {
	if key, ok := s.lookupCachedKey(kid, false); ok {
		return key.pub, key.err
	}
	_, err := s.GetJWKS(ctx, false)
	if err != nil {
		return nil, err
	}
	if key, ok := s.lookupCachedKey(kid, true); ok {
		return key.pub, key.err
	}

	err = s.refreshForUnknownKey(ctx, kid)
	if err != nil {
		return nil, err
	}
	if key, ok := s.lookupCachedKey(kid, true); ok {
		return key.pub, key.err
	}
	return nil, &KeyNotFoundError{Kid: kid}
}

// refreshForUnknownKey fetches the JWKS again for a kid it lacks, unless
// another unknown kid did so within the cooldown. The kid is read before the
// signature is checked, so anyone can send tokens with made-up ones, and each
// would otherwise cost a request to IdentityX.
func (s *TokenService) refreshForUnknownKey(ctx context.Context, kid string) error {
	// Tokens with unknown keys wait here for the fetch in progress, as it may
	// bring theirs. Tokens with a known key never get here.
	s.unknownKeyMu.Lock()
	defer s.unknownKeyMu.Unlock()

	if _, ok := s.lookupCachedKey(kid, true); ok {
		return nil
	}
	if !s.lastUnknownKey.IsZero() && time.Since(s.lastUnknownKey) < s.unknownKeyCooldown {
		return nil
	}
	s.lastUnknownKey = time.Now()

	// A caller that hangs up must not use up the cooldown without a fetch.
	// The HTTP client has its own timeout.
	_, err := s.GetJWKS(context.WithoutCancel(ctx), true)
	return err
}

func (s *TokenService) lookupCachedKey(kid string, allowStale bool) (decodedJWK, bool) {
	s.mu.RLock()
	hasJWKS := s.jwks != nil && (allowStale || time.Since(s.lastUpdated) < s.cacheTTL)
	key, ok := s.decodedKeys[kid]
	s.mu.RUnlock()
	if !hasJWKS || !ok {
		return decodedJWK{}, false
	}
	return key, true
}

func (s *TokenService) checkClaims(claims *AccessClaims) error {
	// A token without exp never expired: it is malformed, and calling it
	// expired would tell the client to refresh instead of re-authenticating.
	if claims.ExpiresAt == nil {
		return &InvalidTokenError{Cause: errors.New("missing exp claim")}
	}
	now := time.Now()
	if now.After(claims.ExpiresAt.Time) {
		return &TokenExpiredError{ExpiredAt: claims.ExpiresAt.Time}
	}
	if claims.NotBefore != nil && now.Before(claims.NotBefore.Time) {
		return &TokenNotYetValidError{ValidAt: claims.NotBefore.Time}
	}

	if claims.Issuer != s.client.issuer {
		return &InvalidIssuerError{Got: claims.Issuer, Expected: s.client.issuer}
	}

	// The audience is the project the token was minted for: a token from
	// another project, even one signed by the same IdentityX, is refused.
	project := s.client.projectID.String()
	if !slices.Contains(claims.Audience, project) {
		return &InvalidAudienceError{Got: claims.Audience, Expected: project}
	}

	if s.client.domain != "" && (claims.Sub.Domain == nil || *claims.Sub.Domain != s.client.domain) {
		got := ""
		if claims.Sub.Domain != nil {
			got = *claims.Sub.Domain
		}
		return &InvalidDomainError{Got: got, Expected: s.client.domain}
	}
	return nil
}
