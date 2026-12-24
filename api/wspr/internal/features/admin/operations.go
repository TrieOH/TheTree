package admin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"lib/crypto"
	"wspr/errs"
	"wspr/internal/authz"
	"wspr/internal/names"
	"wspr/internal/sqlc"
	"wspr/models"

	"github.com/TrieOH/ts/kit/database"
)

const (
	tokenPrefix       = "wspr_adm_" //nolint:gosec // the prefix every token starts with, not a token
	sessionLifetime   = 7 * 24 * time.Hour
	MinPasswordLength = 12
)

type Deps struct {
	DB *sqlc.DB
	Tx database.TxRunner
}

type Operations struct {
	Deps

	limiter *limiter
}

func New(d Deps) *Operations { return &Operations{Deps: d, limiter: newLimiter()} }

// Create makes the install's super admin. There can be only one.
func (o *Operations) Create(ctx context.Context, handle, email, password string) (*models.Admin, error) {
	// The database refuses a second one too. Asking first gives the right
	// reason when the handle is also taken.
	_, err := o.DB.GetAdmin(ctx)
	if err == nil {
		return nil, errs.ErrAdminExists
	}
	if !errors.Is(err, errs.ErrNoAdmin) {
		return nil, err
	}
	err = names.CheckHandle(handle)
	if err != nil {
		return nil, err
	}
	err = CheckEmail(email)
	if err != nil {
		return nil, err
	}
	email = normalizeEmail(email)
	hash, err := hashPassword(password)
	if err != nil {
		return nil, err
	}
	return o.DB.CreateAdmin(ctx, sqlc.CreateAdminParams{Handle: handle, Email: email, PasswordHash: hash})
}

func (o *Operations) ResetPassword(ctx context.Context, password string) error {
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	return o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.DB.SetAdminPassword(ctx, hash)
		if err != nil {
			return err
		}
		return o.DB.DeleteAdminSessions(ctx)
	})
}

func (o *Operations) Login(ctx context.Context, body models.LoginInput) (*models.Session, error) {
	done, err := o.limiter.admit(ctx)
	if err != nil {
		return nil, err
	}
	defer done()

	admin, err := o.DB.GetAdmin(ctx)
	if errors.Is(err, errs.ErrNoAdmin) {
		return nil, errs.ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	// The password is checked even for a wrong email, so how long the answer
	// takes doesn't tell which one was wrong.
	err = crypto.Verify(body.Password, admin.PasswordHash)
	if err != nil && !errors.Is(err, crypto.ErrMismatch) {
		return nil, err
	}
	if err != nil || normalizeEmail(body.Email) != admin.Email {
		o.limiter.failed()
		return nil, errs.ErrInvalidCredentials
	}

	token := newToken()
	expiresAt := time.Now().Add(sessionLifetime)
	err = o.DB.CreateAdminSession(ctx, sqlc.CreateAdminSessionParams{TokenHash: hashToken(token), ExpiresAt: expiresAt})
	if err != nil {
		return nil, err
	}
	err = o.DB.DeleteExpiredAdminSessions(ctx)
	if err != nil {
		return nil, err
	}
	return &models.Session{Token: token, ExpiresAt: expiresAt}, nil
}

func (o *Operations) Logout(ctx context.Context, caller authz.Caller) error {
	return o.DB.DeleteAdminSession(ctx, caller.SessionHash)
}

func (*Operations) GetMe(_ context.Context, caller authz.Caller) (*models.Me, error) {
	return &models.Me{Handle: caller.Handle}, nil
}

func (o *Operations) Authenticate(ctx context.Context, token string) (context.Context, error) {
	if !strings.HasPrefix(token, tokenPrefix) {
		return nil, errs.ErrInvalidToken
	}
	hash := hashToken(token)
	admin, err := o.DB.GetAdminBySession(ctx, hash)
	if err != nil {
		return nil, err
	}
	return authz.WithCaller(ctx, authz.Caller{OwnerID: admin.OwnerID, Handle: admin.Handle, SessionHash: hash}), nil
}

func newToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails: it crashes the process instead
	return tokenPrefix + base64.RawURLEncoding.EncodeToString(b)
}

// hashToken needs no salt or slow hash: the token is 32 random bytes.
func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func CheckEmail(email string) error {
	if !strings.Contains(normalizeEmail(email), "@") {
		return errs.ErrInvalidEmail
	}
	return nil
}

func CheckPassword(password string) error {
	if utf8.RuneCountInString(password) < MinPasswordLength {
		return errs.ErrPasswordTooShort
	}
	return nil
}

func hashPassword(password string) (string, error) {
	err := CheckPassword(password)
	if err != nil {
		return "", err
	}
	return crypto.Hash(password, crypto.Default)
}

func normalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }
