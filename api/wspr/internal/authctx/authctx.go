// Package authctx stores the authenticated caller on context.Context.
package authctx

import (
	"context"
	"uuid"
)

type Kind string

const (
	KindAdmin      Kind = "admin"
	KindIDXUser    Kind = "idx_user"
	KindServiceKey Kind = "service_key"
)

type Caller struct {
	Kind          Kind
	AdminID       uuid.UUID
	ActorID       uuid.UUID
	Email         string
	EmailVerified bool
	ServiceKeyID  uuid.UUID
	EnvironmentID uuid.UUID
	LookupHash    string
}

type ctxKey struct{}

func WithCaller(ctx context.Context, c Caller) context.Context {
	return context.WithValue(ctx, ctxKey{}, c)
}

func From(ctx context.Context) (Caller, bool) {
	c, ok := ctx.Value(ctxKey{}).(Caller)
	return c, ok
}

// RoleRank orders environment roles: read < write < manage.
func RoleRank(role string) int {
	switch role {
	case "read":
		return 1
	case "write":
		return 2
	case "manage":
		return 3
	default:
		return 0
	}
}
