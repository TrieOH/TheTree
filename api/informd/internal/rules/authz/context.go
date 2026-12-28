package authz

import (
	"context"

	"Informd/models"
)

type (
	keyCtx         struct{}
	claimedUserCtx struct{}
)

// WithKey makes an app key the caller. It has no identity on purpose: every
// check that asks for a person refuses it.
func WithKey(ctx context.Context, key *models.AppKey) context.Context {
	return context.WithValue(ctx, keyCtx{}, key)
}

// Key is the app key calling, nil when a person or nobody is.
func Key(ctx context.Context) *models.AppKey {
	key, _ := ctx.Value(keyCtx{}).(*models.AppKey)
	return key
}

// WithClaimedUser keeps the user an app says it acts for.
func WithClaimedUser(ctx context.Context, user string) context.Context {
	return context.WithValue(ctx, claimedUserCtx{}, user)
}

// ClaimedUser is who the app says it acts for. Nothing proves it.
func ClaimedUser(ctx context.Context) string {
	user, _ := ctx.Value(claimedUserCtx{}).(string)
	return user
}
