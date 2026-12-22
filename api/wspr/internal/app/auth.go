package app

import (
	"wspr/internal/features/admin"
	"wspr/internal/features/keys"

	"github.com/TrieOH/ts/kit/httpserver"
)

// authenticators checks WSPR's own credentials: an admin's session, and what
// a service sends to get its bundle.
func authenticators(admins *admin.Operations, serviceKeys *keys.Operations) httpserver.Authenticators {
	return httpserver.Authenticators{
		JWT:    admins.Authenticate,
		APIKey: serviceKeys.Authenticate,
	}
}
