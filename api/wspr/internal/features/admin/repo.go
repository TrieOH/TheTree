package admin

import (
	"context"
	"time"

	"wspr/errs"
	"wspr/internal/sqlc"
	"wspr/models"
	"wspr/ports"

	"github.com/TrieOH/ts/kit/database"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.AdminRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{q: q, dbe: database.NewErrorHandler(errs.ErrNoAdmin)}
}

func (r *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, r.q) }

func (r *Repo) Create(ctx context.Context, handle, email, passwordHash string) (*models.Admin, error) {
	row, err := r.db(ctx).CreateAdmin(ctx, sqlc.CreateAdminParams{Handle: handle, Email: email, PasswordHash: passwordHash})
	return database.One(row, err, r.dbe, func(a sqlc.CreateAdminRow) models.Admin { return models.Admin(a) })
}

func (r *Repo) Get(ctx context.Context) (*models.Admin, error) {
	row, err := r.db(ctx).GetAdmin(ctx)
	return database.One(row, err, r.dbe, func(a sqlc.GetAdminRow) models.Admin { return models.Admin(a) })
}

func (r *Repo) SetPassword(ctx context.Context, passwordHash string) error {
	n, err := r.db(ctx).SetAdminPassword(ctx, passwordHash)
	if err == nil && n == 0 {
		return errs.ErrNoAdmin
	}
	return r.dbe(err)
}

func (r *Repo) CreateSession(ctx context.Context, tokenHash []byte, expiresAt time.Time) error {
	return r.dbe(r.db(ctx).CreateAdminSession(ctx, sqlc.CreateAdminSessionParams{TokenHash: tokenHash, ExpiresAt: expiresAt}))
}

func (r *Repo) GetBySession(ctx context.Context, tokenHash []byte) (*models.Admin, error) {
	row, err := r.db(ctx).GetAdminBySession(ctx, tokenHash)
	if err != nil {
		return nil, r.dbe(err, errs.ErrInvalidToken)
	}
	admin := new(models.Admin(row))
	return admin, nil
}

func (r *Repo) DeleteSession(ctx context.Context, tokenHash []byte) error {
	return r.dbe(r.db(ctx).DeleteAdminSession(ctx, tokenHash))
}

func (r *Repo) DeleteSessions(ctx context.Context) error {
	return r.dbe(r.db(ctx).DeleteAdminSessions(ctx))
}

func (r *Repo) DeleteExpiredSessions(ctx context.Context) error {
	return r.dbe(r.db(ctx).DeleteExpiredAdminSessions(ctx))
}
