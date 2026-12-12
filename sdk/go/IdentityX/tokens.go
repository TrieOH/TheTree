package idx

import (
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
)

type AccessSub struct {
	ID         uuid.UUID  `json:"id"`
	ProjectID  *uuid.UUID `json:"project_id"`
	Email      *string    `json:"email"`
	Type       ActorType  `json:"type"`
	VerifiedAt *time.Time `json:"verified_at"`
	// Domain is the project's verified domain, nil when it has none.
	Domain   *string         `json:"domain,omitempty"`
	Metadata json.RawMessage `json:"metadata"`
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
	client      *Client
	mu          sync.RWMutex
	jwks        *JWKS
	lastUpdated time.Time
	cacheTTL    time.Duration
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

	s.mu.Lock()
	defer s.mu.Unlock()

	if !forceRefresh {
		// Re-check with write lock (another goroutine may have updated).
		if s.jwks != nil && time.Since(s.lastUpdated) < s.cacheTTL {
			return s.jwks, nil
		}
	}

	var res JWKS
	req := s.client.http.R().SetContext(ctx).
		SetQueryParam("project_id", s.client.projectID.String()).
		SetResult(&res)
	err := s.client.send(req, http.MethodGet, "/.well-known/jwks.json")
	if err != nil {
		if s.jwks != nil {
			return s.jwks, nil // stale cache fallback on network error
		}
		return nil, err
	}

	s.jwks = &res
	s.lastUpdated = time.Now()
	return s.jwks, nil
}

// ValidateToken parses and verifies the signature of a raw JWT string,
// returning the raw *jwt.Token. Prefer VerifyAccessToken for full claim
// validation.
func (s *TokenService) ValidateToken(ctx context.Context, tokenStr string) (*jwt.Token, error) {
	keyFunc := func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodEd25519); !ok {
			return nil, &InvalidTokenError{Cause: fmt.Errorf("unexpected signing method: %T", token.Method)}
		}

		kid, ok := token.Header["kid"].(string)
		if !ok || kid == "" {
			return nil, &InvalidTokenError{Cause: errors.New("missing kid header")}
		}

		jwks, err := s.GetJWKS(ctx, false)
		if err != nil {
			return nil, err
		}
		for _, key := range jwks.Keys {
			if key.Kid == kid {
				return s.decodeKey(key)
			}
		}

		// Not in cache — try a forced refresh once.
		jwks, err = s.GetJWKS(ctx, true)
		if err != nil {
			return nil, err
		}
		for _, key := range jwks.Keys {
			if key.Kid == kid {
				return s.decodeKey(key)
			}
		}

		return nil, &KeyNotFoundError{Kid: kid}
	}

	token, err := jwt.Parse(tokenStr, keyFunc)
	if err != nil {
		return nil, &InvalidTokenError{Cause: err}
	}
	return token, nil
}

func (s *TokenService) decodeKey(key JWK) (any, error) {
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

// VerifyAccessToken fully validates a raw access token string: signature,
// expiry, nbf, issuer, audience and, when pinned, domain. Returns the parsed AccessClaims on success.
func (s *TokenService) VerifyAccessToken(ctx context.Context, tokenStr string) (*AccessClaims, error) {
	claims := &AccessClaims{}

	// Parse unverified first to extract kid so we can fetch the right key
	// without validating claims we haven't checked yet.
	parser := jwt.NewParser(jwt.WithoutClaimsValidation())
	token, _, err := parser.ParseUnverified(tokenStr, claims)
	if err != nil {
		return nil, &InvalidTokenError{Cause: err}
	}

	kid, ok := token.Header["kid"].(string)
	if !ok || kid == "" {
		return nil, &InvalidTokenError{Cause: errors.New("missing kid header")}
	}

	keyFunc := func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodEd25519); !ok {
			return nil, &InvalidTokenError{Cause: fmt.Errorf("unexpected signing method: %T", token.Method)}
		}
		return s.keyFor(ctx, kid)
	}

	token, err = jwt.ParseWithClaims(tokenStr, claims, keyFunc)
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

	err = ensureNotRefresh(parser, tokenStr)
	if err != nil {
		return nil, err
	}

	return claims, nil
}

// keyFor is the public key with id kid, from the cached JWKS or, when the
// cache doesn't have it, from one forced refresh.
func (s *TokenService) keyFor(ctx context.Context, kid string) (any, error) {
	for _, force := range []bool{false, true} {
		jwks, err := s.GetJWKS(ctx, force)
		if err != nil {
			return nil, err
		}
		for _, key := range jwks.Keys {
			if key.Kid == kid {
				return s.decodeKey(key)
			}
		}
	}
	return nil, &KeyNotFoundError{Kid: kid}
}

// checkClaims checks a verified token's claims: expiry, nbf, issuer,
// audience and, when pinned, domain.
func (s *TokenService) checkClaims(claims *AccessClaims) error {
	// Time validation.
	now := time.Now()
	if claims.ExpiresAt == nil || now.After(claims.ExpiresAt.Time) {
		expAt := time.Time{}
		if claims.ExpiresAt != nil {
			expAt = claims.ExpiresAt.Time
		}
		return &TokenExpiredError{ExpiredAt: expAt}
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

// ensureNotRefresh refuses a refresh token: it is signed by the same key and
// decodes into AccessClaims without error, but only it carries
// subject.access_jti.
func ensureNotRefresh(parser *jwt.Parser, tokenStr string) error {
	probe := &struct {
		jwt.RegisteredClaims

		Sub struct {
			AccessJTI *string `json:"access_jti"`
		} `json:"subject"`
	}{}
	_, _, err := parser.ParseUnverified(tokenStr, probe)
	if err != nil {
		return &InvalidTokenError{Cause: err}
	}
	if probe.Sub.AccessJTI != nil {
		return &InvalidTokenError{Cause: errors.New("a refresh token is not an access token")}
	}
	return nil
}
