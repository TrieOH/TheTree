package oauth_providers_test

import (
	"testing"

	"IdentityX/internal/testsetup/identityxtest"
	"lib/testing/apitest"
)

type OAuthProviders struct{ identityxtest.Suite }

func TestOAuthProviders(t *testing.T) { apitest.Run(t, new(OAuthProviders)) }
