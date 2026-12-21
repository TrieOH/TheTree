// Package admin is the admin feature: login, caller introspection, and IDX config.
package admin

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
	"wspr/errs"
	"wspr/internal/authz"
	"wspr/internal/sqlc"
	"wspr/internal/wsprcrypto"
	"wspr/models"
	"wspr/ports"

	libcrypto "lib/crypto"
	"github.com/jackc/pgx/v5"
)

type Deps struct {
	Admin   ports.AdminRepo
	Q       *sqlc.Queries
	RootKey []byte
}

type Operations struct {
	Deps
	mu       sync.Mutex
	attempts map[string][]time.Time
}

func New(d Deps) *Operations {
	return &Operations{
		Deps:     d,
		attempts: map[string][]time.Time{},
	}
}

const (
	maxLoginAttempts = 5
	loginWindow      = time.Minute
)

func (o *Operations) checkRateLimit(email string) error {
	key := strings.ToLower(strings.TrimSpace(email))
	now := time.Now()
	cutoff := now.Add(-loginWindow)

	o.mu.Lock()
	defer o.mu.Unlock()
	prev := o.attempts[key]
	kept := prev[:0]
	for _, ts := range prev {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= maxLoginAttempts {
		o.attempts[key] = kept
		return errs.ErrLoginRateLimited
	}
	o.attempts[key] = append(kept, now)
	return nil
}

func (o *Operations) AdminLogin(ctx context.Context, body models.AdminLoginInput) (*models.AdminLoginResponse, error) {
	if err := o.checkRateLimit(body.Email); err != nil {
		return nil, err
	}
	adm, err := o.Q.GetAdminByEmail(ctx, body.Email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errs.ErrInvalidCredentials
		}
		return nil, err
	}
	if err := libcrypto.Verify(body.Password, adm.PasswordHash); err != nil {
		return nil, errs.ErrInvalidCredentials
	}
	raw, hash, err := wsprcrypto.GenerateSessionToken()
	if err != nil {
		return nil, err
	}
	expiresAt := time.Now().Add(24 * time.Hour)
	if _, err := o.Q.CreateAdminSession(ctx, sqlc.CreateAdminSessionParams{
		AdminID:   adm.ID,
		TokenHash: hash,
		ExpiresAt: expiresAt,
	}); err != nil {
		return nil, err
	}
	return &models.AdminLoginResponse{
		Token:     raw,
		ExpiresAt: expiresAt,
	}, nil
}

func (o *Operations) GetAdminMe(ctx context.Context) (*models.CallerIdentity, error) {
	c, err := authz.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	return &models.CallerIdentity{
		Kind:          string(c.Kind),
		Email:         c.Email,
		EmailVerified: true,
		ActorID:       c.AdminID,
	}, nil
}

func (o *Operations) GetUserMe(ctx context.Context) (*models.CallerIdentity, error) {
	c, err := authz.RequireIDXUser(ctx)
	if err != nil {
		return nil, err
	}
	return &models.CallerIdentity{
		Kind:          string(c.Kind),
		Email:         c.Email,
		EmailVerified: c.EmailVerified,
		ActorID:       c.ActorID,
	}, nil
}

func (o *Operations) GetIdxConfig(ctx context.Context) (*models.IdxConfig, error) {
	if _, err := authz.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	row, err := o.Q.GetIdxConfig(ctx)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errs.ErrIdxNotConfigured
		}
		return nil, err
	}
	return &models.IdxConfig{
		Issuer:         row.Issuer,
		JwksURL:        row.JwksUrl,
		ProjectID:      row.ProjectID,
		ServiceActorID: row.ServiceActorID,
		UpdatedAt:      row.UpdatedAt,
	}, nil
}

func (o *Operations) SetIdxConfig(ctx context.Context, body models.SetIdxConfigInput) (*models.IdxConfig, error) {
	if _, err := authz.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	nonce, ct, err := wsprcrypto.SealAESGCM(o.RootKey, []byte(body.APIKey), wsprcrypto.IdxAPIKeyAAD())
	if err != nil {
		return nil, err
	}
	row, err := o.Q.UpsertIdxConfig(ctx, sqlc.UpsertIdxConfigParams{
		Issuer:           body.Issuer,
		JwksUrl:          body.JwksURL,
		ProjectID:        body.ProjectID,
		ServiceActorID:   body.ServiceActorID,
		ApiKeyCiphertext: ct,
		ApiKeyNonce:      nonce,
	})
	if err != nil {
		return nil, err
	}
	return &models.IdxConfig{
		Issuer:         row.Issuer,
		JwksURL:        row.JwksUrl,
		ProjectID:      row.ProjectID,
		ServiceActorID: row.ServiceActorID,
		UpdatedAt:      row.UpdatedAt,
	}, nil
}
