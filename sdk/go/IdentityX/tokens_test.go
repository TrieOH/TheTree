package idx

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
)

// verifier serves one Ed25519 key as the JWKS and signs tokens with it.
type verifier struct {
	client *Client
	priv   ed25519.PrivateKey
	kid    string
}

func newVerifier(t *testing.T) *verifier {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	kid := uuid.New().String()
	jwks := JWKS{Keys: []JWK{{Kty: "OKP", Crv: "Ed25519", X: base64.RawURLEncoding.EncodeToString(pub), Kid: kid}}}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jwks)
	}))
	t.Cleanup(srv.Close)

	client, err := NewClient(Config{BaseURL: srv.URL, APIKey: "test-api-key", ProjectID: uuid.New()})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return &verifier{client: client, priv: priv, kid: kid}
}

func (v *verifier) sign(t *testing.T, claims jwt.Claims) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	token.Header["kid"] = v.kid
	signed, err := token.SignedString(v.priv)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return signed
}

func (v *verifier) registered() jwt.RegisteredClaims {
	return jwt.RegisteredClaims{
		Issuer:    DefaultIssuer,
		Audience:  jwt.ClaimStrings{v.client.projectID.String()},
		ID:        uuid.New().String(),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}
}

func TestVerifyAccessTokenAcceptsAccessToken(t *testing.T) {
	v := newVerifier(t)
	id := uuid.New()
	token := v.sign(t, &AccessClaims{RegisteredClaims: v.registered(), Sub: AccessSub{ID: id, Type: "human"}})

	claims, err := v.client.Tokens.VerifyAccessToken(context.Background(), token)
	if err != nil {
		t.Fatalf("VerifyAccessToken: %v", err)
	}
	if claims.Sub.ID != id {
		t.Fatalf("subject id = %v, want %v", claims.Sub.ID, id)
	}
}

// Regression for #221: time claims must come back as their own typed
// errors. The Backends answer token-expired only for *TokenExpiredError, so
// an expired token wrapped in *InvalidTokenError (what jwt.ParseWithClaims
// with claims validation on does) turns every expiry into invalid-token and
// clients log out instead of refreshing.
func TestVerifyAccessTokenTimeClaims(t *testing.T) {
	v := newVerifier(t)
	sign := func(edit func(*jwt.RegisteredClaims)) string {
		reg := v.registered()
		edit(&reg)
		return v.sign(t, &AccessClaims{RegisteredClaims: reg, Sub: AccessSub{ID: uuid.New(), Type: "human"}})
	}

	t.Run("expired", func(t *testing.T) {
		exp := time.Now().Add(-time.Minute).Truncate(time.Second)
		token := sign(func(r *jwt.RegisteredClaims) { r.ExpiresAt = jwt.NewNumericDate(exp) })
		_, err := v.client.Tokens.VerifyAccessToken(context.Background(), token)
		got, ok := errors.AsType[*TokenExpiredError](err)
		if !ok {
			t.Fatalf("err = %T (%v), want *TokenExpiredError", err, err)
		}
		if !got.ExpiredAt.Equal(exp) {
			t.Fatalf("ExpiredAt = %v, want %v", got.ExpiredAt, exp)
		}
		if _, ok := errors.AsType[*InvalidTokenError](err); ok {
			t.Fatal("an expired token must not also be an *InvalidTokenError")
		}
	})

	t.Run("not yet valid", func(t *testing.T) {
		token := sign(func(r *jwt.RegisteredClaims) { r.NotBefore = jwt.NewNumericDate(time.Now().Add(time.Hour)) })
		_, err := v.client.Tokens.VerifyAccessToken(context.Background(), token)
		if _, ok := errors.AsType[*TokenNotYetValidError](err); !ok {
			t.Fatalf("err = %T (%v), want *TokenNotYetValidError", err, err)
		}
	})

	t.Run("missing exp", func(t *testing.T) {
		token := sign(func(r *jwt.RegisteredClaims) { r.ExpiresAt = nil })
		_, err := v.client.Tokens.VerifyAccessToken(context.Background(), token)
		if _, ok := errors.AsType[*InvalidTokenError](err); !ok {
			t.Fatalf("err = %T (%v), want *InvalidTokenError", err, err)
		}
		if _, ok := errors.AsType[*TokenExpiredError](err); ok {
			t.Fatal("a token without exp is malformed, not expired")
		}
	})
}

func TestVerifyAccessTokenRejectsRefreshToken(t *testing.T) {
	v := newVerifier(t)
	token := v.sign(t, &RefreshClaims{RegisteredClaims: v.registered(), Sub: RefreshSub{ID: uuid.New(), AccessJTI: uuid.New()}})

	_, err := v.client.Tokens.VerifyAccessToken(context.Background(), token)
	if _, ok := errors.AsType[*InvalidTokenError](err); !ok {
		t.Fatalf("want InvalidTokenError for a refresh token, got %v", err)
	}
}

func TestVerifyAccessTokenRefusesAnotherProjectsAudience(t *testing.T) {
	v := newVerifier(t)
	reg := v.registered()
	reg.Audience = jwt.ClaimStrings{uuid.New().String()}
	token := v.sign(t, &AccessClaims{RegisteredClaims: reg, Sub: AccessSub{ID: uuid.New(), Type: "human"}})

	_, err := v.client.Tokens.VerifyAccessToken(context.Background(), token)
	if _, ok := errors.AsType[*InvalidAudienceError](err); !ok {
		t.Fatalf("err = %v, want InvalidAudienceError", err)
	}
}

func TestVerifyAccessTokenChecksPinnedDomain(t *testing.T) {
	v := newVerifier(t)
	v.client.domain = "payssage.trieoh.com"
	other := new("evil.example.com")

	for name, domain := range map[string]*string{"missing": nil, "different": other} {
		token := v.sign(t, &AccessClaims{RegisteredClaims: v.registered(), Sub: AccessSub{ID: uuid.New(), Type: "human", Domain: domain}})
		_, err := v.client.Tokens.VerifyAccessToken(context.Background(), token)
		if _, ok := errors.AsType[*InvalidDomainError](err); !ok {
			t.Fatalf("%s: err = %v, want InvalidDomainError", name, err)
		}
	}

	pinned := new("payssage.trieoh.com")
	token := v.sign(t, &AccessClaims{RegisteredClaims: v.registered(), Sub: AccessSub{ID: uuid.New(), Type: "human", Domain: pinned}})
	_, err := v.client.Tokens.VerifyAccessToken(context.Background(), token)
	if err != nil {
		t.Fatalf("pinned domain: %v", err)
	}
}
