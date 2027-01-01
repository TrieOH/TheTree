package profiles_test

import (
	"testing"

	"IdentityX/internal/testsetup/identityxtest"
	"lib/testing/apitest"
)

type Profiles struct{ identityxtest.Suite }

func TestProfiles(t *testing.T) { apitest.Run(t, new(Profiles)) }

func (s *Profiles) BeforeAll() {
	s.Admin("admin@example.com")
	s.Person("ana@example.com")
	s.Person("bia@example.com")
}
