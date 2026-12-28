package authz

import (
	"context"

	"Informd/models"
)

type (
	keyCtx         struct{}
	claimedUserCtx struct{}
	sessionCtx     struct{}
)

// WithSession keeps the caller's own token, for what they ask of IdentityX
// through Informd.
func WithSession(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, sessionCtx{}, token)
}

func Session(ctx context.Context) string {
	token, _ := ctx.Value(sessionCtx{}).(string)
	return token
}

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
