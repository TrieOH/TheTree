// Package idxauth dynamically verifies IdentityX Ed25519 JWTs using the
// idx_config row in Postgres (no restart required after `wspr idx connect`).
package idxauth

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"
	"uuid"
	"wspr/errs"
	"wspr/internal/authctx"
	"wspr/internal/sqlc"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
)

type accessSub struct {
	ID         uuid.UUID  `json:"id"`
	ProjectID  *uuid.UUID `json:"project_id"`
	Email      *string    `json:"email"`
	VerifiedAt *time.Time `json:"verified_at"`
}

type accessClaims struct {
	jwt.RegisteredClaims
	Sub accessSub `json:"subject"`
}

type jwk struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	Kid string `json:"kid"`
	X   string `json:"x"`
}

type jwksDoc struct {
	Keys []jwk `json:"keys"`
}

type Verifier struct {
	q    *sqlc.Queries
	http *http.Client

	mu        sync.RWMutex
	cachedURL string
	keys      map[string]ed25519.PublicKey
	fetchedAt time.Time
}

func NewVerifier(q *sqlc.Queries) *Verifier {
	return &Verifier{
		q:    q,
		http: &http.Client{Timeout: 5 * time.Second},
		keys: map[string]ed25519.PublicKey{},
	}
}

func (v *Verifier) Verify(ctx context.Context, tokenStr string) (authctx.Caller, error) {
	cfg, err := v.q.GetIdxConfig(ctx)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return authctx.Caller{}, errs.ErrInvalidSession
		}
		return authctx.Caller{}, err
	}

	claims := &accessClaims{}
	parser := jwt.NewParser(jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}))
	tok, err := parser.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		return v.getKey(ctx, cfg.JwksUrl, kid)
	})
	if err != nil || !tok.Valid {
		return authctx.Caller{}, errs.ErrInvalidSession
	}
	if cfg.Issuer != "" && claims.Issuer != cfg.Issuer {
		return authctx.Caller{}, errs.ErrInvalidSession
	}
	if claims.Sub.ProjectID == nil || *claims.Sub.ProjectID != cfg.ProjectID {
		return authctx.Caller{}, errs.ErrInvalidSession
	}
	email := ""
	if claims.Sub.Email != nil {
		email = *claims.Sub.Email
	}
	verified := claims.Sub.VerifiedAt != nil

	// Apply pending invites if the user's email is verified in IDX.
	if verified && email != "" {
		invites, err := v.q.ListPendingInvitesByEmail(ctx, email)
		if err == nil {
			actorID := claims.Sub.ID
			for _, inv := range invites {
				_, _ = v.q.UpsertEnvMembership(ctx, sqlc.UpsertEnvMembershipParams{
					EnvironmentID: inv.EnvironmentID,
					Email:         email,
					Role:          inv.Role,
					ActorID:       &actorID,
				})
				_ = v.q.MarkInviteApplied(ctx, inv.ID)
			}
		}
	}

	return authctx.Caller{
		Kind:          authctx.KindIDXUser,
		ActorID:       claims.Sub.ID,
		Email:         email,
		EmailVerified: verified,
	}, nil
}

func (v *Verifier) getKey(ctx context.Context, jwksURL, kid string) (ed25519.PublicKey, error) {
	v.mu.RLock()
	if v.cachedURL == jwksURL && time.Since(v.fetchedAt) < 2*time.Minute {
		if k, ok := v.keys[kid]; ok {
			v.mu.RUnlock()
			return k, nil
		}
	}
	v.mu.RUnlock()

	if err := v.refresh(ctx, jwksURL); err != nil {
		return nil, err
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	if kid != "" {
		if k, ok := v.keys[kid]; ok {
			return k, nil
		}
	}
	// Fallback if single key and no kid
	if kid == "" && len(v.keys) == 1 {
		for _, k := range v.keys {
			return k, nil
		}
	}
	return nil, fmt.Errorf("jwks key %q not found", kid)
}

func (v *Verifier) refresh(ctx context.Context, jwksURL string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, jwksURL, nil)
	if err != nil {
		return err
	}
	resp, err := v.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("jwks status %d", resp.StatusCode)
	}
	var doc jwksDoc
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return err
	}
	keys := make(map[string]ed25519.PublicKey, len(doc.Keys))
	for _, k := range doc.Keys {
		if k.Kty != "OKP" || k.Crv != "Ed25519" {
			continue
		}
		raw, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil || len(raw) != ed25519.PublicKeySize {
			continue
		}
		keys[k.Kid] = ed25519.PublicKey(raw)
	}
	v.mu.Lock()
	v.cachedURL = jwksURL
	v.keys = keys
	v.fetchedAt = time.Now()
	v.mu.Unlock()
	return nil
}
