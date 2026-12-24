// Package authz answers who is calling and what they may do. Every
// operation on a project or an environment goes through it.
package authz

import (
	"context"
	"uuid"

	"wspr/errs"
	"wspr/internal/sqlc"
	"wspr/models"
)

// Caller is the owner a request acts as.
type Caller struct {
	OwnerID     uuid.UUID
	Handle      string
	SessionHash []byte
}

type callerKey struct{}

func WithCaller(ctx context.Context, c Caller) context.Context {
	return context.WithValue(ctx, callerKey{}, c)
}

// CallerFrom fails closed: an operation reached without a caller answers 401.
func CallerFrom(ctx context.Context) (Caller, error) {
	c, ok := ctx.Value(callerKey{}).(Caller)
	if !ok || c.OwnerID == (uuid.UUID{}) {
		return Caller{}, errs.ErrInvalidToken
	}
	return c, nil
}

type Authz struct{ db *sqlc.DB }

func New(db *sqlc.DB) *Authz { return &Authz{db: db} }

// OwnProject is the project owner/slug, when the caller owns it. Anyone
// else's is not found. Being the super admin changes nothing here.
func (a *Authz) OwnProject(ctx context.Context, caller Caller, owner, slug string) (*models.Project, error) {
	return a.db.GetOwnProject(ctx, sqlc.GetOwnProjectParams{Owner: owner, Project: slug, CallerID: caller.OwnerID})
}

// Environment is the environment ref names, when the caller has at least the
// needed role on it. One they can't reach at all is not found.
func (a *Authz) Environment(ctx context.Context, caller Caller, ref models.EnvironmentRef, needed models.Role) (*models.Environment, error) {
	env, err := a.db.GetEnvironment(ctx, sqlc.GetEnvironmentParams{
		Owner: ref.Owner, Project: ref.Project, Environment: ref.Environment, CallerID: caller.OwnerID,
	})
	if err != nil {
		return nil, err
	}
	return withRole(new(env.Managed()), needed)
}

func withRole(env *models.Environment, needed models.Role) (*models.Environment, error) {
	if !env.Role.Includes(needed) {
		return nil, errs.ErrInsufficientRole
	}
	return env, nil
}
