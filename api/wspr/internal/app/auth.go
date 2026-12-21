package app

import (
	"context"

	"wspr/errs"
	"wspr/internal/features/admin"

	"github.com/TrieOH/ts/kit/httpserver"
)

// authenticators checks WSPR's own credentials. There are no service keys
// yet, so every one is turned away.
func authenticators(admins *admin.Operations) httpserver.Authenticators {
	return httpserver.Authenticators{
		JWT: admins.Authenticate,
		APIKey: func(context.Context, string) (context.Context, error) {
			return nil, errs.ErrInvalidServiceKey
		},
	}
}
