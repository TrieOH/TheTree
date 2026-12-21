// Package authz answers who is calling and what they may do. Every
// operation on a project or an environment goes through it.
package authz

import (
	"context"
	"uuid"

	"wspr/errs"
	"wspr/models"
	"wspr/ports"
)

// Caller is the owner a request acts as.
type Caller struct {
	OwnerID uuid.UUID
	Handle  string
	// SessionHash is the hash of the session token the request carried.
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

type Authz struct{ projects ports.ProjectRepo }

func New(projects ports.ProjectRepo) *Authz { return &Authz{projects: projects} }

// OwnProject is the project owner/slug, when the caller owns it. Anyone
// else's is not found. Being the super admin changes nothing here.
func (a *Authz) OwnProject(ctx context.Context, owner, slug string) (*models.Project, error) {
	c, err := CallerFrom(ctx)
	if err != nil {
		return nil, err
	}
	return a.projects.GetOwn(ctx, c.OwnerID, owner, slug)
}

// Environment is the environment ref names, when the caller has at least the
// needed role on it. One they can't reach at all is not found.
func (a *Authz) Environment(ctx context.Context, ref models.EnvironmentRef, needed models.Role) (*models.Environment, error) {
	c, err := CallerFrom(ctx)
	if err != nil {
		return nil, err
	}
	env, err := a.projects.GetEnvironment(ctx, c.OwnerID, ref)
	if err != nil {
		return nil, err
	}
	if !env.Role.Includes(needed) {
		return nil, errs.ErrInsufficientRole
	}
	return env, nil
}
