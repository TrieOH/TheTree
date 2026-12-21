// Package authz enforces WSPR's per-environment access control.
package authz

import (
	"context"
	"errors"
	"uuid"
	"wspr/errs"
	"wspr/internal/authctx"
	"wspr/internal/sqlc"

	"github.com/jackc/pgx/v5"
)

// RequireAdmin rejects non-admin callers (including IDX users).
func RequireAdmin(ctx context.Context) (authctx.Caller, error) {
	c, ok := authctx.From(ctx)
	if !ok {
		return authctx.Caller{}, errs.ErrInvalidSession
	}
	if c.Kind != authctx.KindAdmin {
		return authctx.Caller{}, errs.ErrInsufficientRole
	}
	return c, nil
}

// RequireIDXUser rejects non-IDX-user callers (including admin tokens).
func RequireIDXUser(ctx context.Context) (authctx.Caller, error) {
	c, ok := authctx.From(ctx)
	if !ok {
		return authctx.Caller{}, errs.ErrInvalidSession
	}
	if c.Kind != authctx.KindIDXUser {
		return authctx.Caller{}, errs.ErrInsufficientRole
	}
	return c, nil
}

// RequireEnvRole checks that the caller has at least minRole ("read", "write", "manage")
// on the given environment, and returns the caller's effective role ("admin", "manage", "write", "read").
func RequireEnvRole(ctx context.Context, q *sqlc.Queries, envID uuid.UUID, minRole string) (authctx.Caller, string, error) {
	c, ok := authctx.From(ctx)
	if !ok {
		return authctx.Caller{}, "", errs.ErrInvalidSession
	}
	if c.Kind == authctx.KindAdmin {
		return c, "admin", nil
	}
	if c.Kind != authctx.KindIDXUser {
		return authctx.Caller{}, "", errs.ErrInsufficientRole
	}
	m, err := q.GetEnvMembership(ctx, sqlc.GetEnvMembershipParams{
		EnvironmentID: envID,
		Email:         c.Email,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return authctx.Caller{}, "", errs.ErrInsufficientRole
		}
		return authctx.Caller{}, "", err
	}
	if authctx.RoleRank(m.Role) < authctx.RoleRank(minRole) {
		return authctx.Caller{}, "", errs.ErrInsufficientRole
	}
	return c, m.Role, nil
}

// CanGrant reports whether a caller with effectiveRole can grant targetRole.
// Nobody can grant more than they have.
func CanGrant(effectiveRole, targetRole string) bool {
	if effectiveRole == "admin" {
		return authctx.RoleRank(targetRole) > 0
	}
	return authctx.RoleRank(effectiveRole) >= authctx.RoleRank(targetRole) && authctx.RoleRank(targetRole) > 0
}
