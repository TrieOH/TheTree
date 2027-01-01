package organizations_test

import (
	"testing"

	"IdentityX/internal/testsetup/identityxtest"
	"lib/testing/apitest"
)

type Organizations struct{ identityxtest.Suite }

func TestOrganizations(t *testing.T) { apitest.Run(t, new(Organizations)) }
