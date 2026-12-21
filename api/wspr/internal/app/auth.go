package app

import (
	"context"

	"wspr/errs"

	"github.com/TrieOH/ts/kit/httpserver"
)

// authenticators checks WSPR's own credentials. There are no sessions and
// no service keys yet, so both turn everyone away.
func authenticators() httpserver.Authenticators {
	return httpserver.Authenticators{
		JWT: func(context.Context, string) (context.Context, error) {
			return nil, errs.ErrInvalidToken
		},
		APIKey: func(context.Context, string) (context.Context, error) {
			return nil, errs.ErrInvalidServiceKey
		},
	}
}
