package oauth_providers_test

import (
	"testing"
	"time"

	"IdentityX/gen/client"
	"IdentityX/internal/testsetup/identityxtest"
	"lib/testing/apitest"
)

const day = 24 * time.Hour

type OAuthProviders struct{ identityxtest.Suite }

func TestOAuthProviders(t *testing.T) { apitest.Run(t, new(OAuthProviders)) }

// leave deactivates an account.
func (s *OAuthProviders) leave(who *identityxtest.Person) {
	s.Helper()
	problem := who.PostDeactivate(client.DeactivateAccountRequest{})
	s.NoProblem(problem)
}
