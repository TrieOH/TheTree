package organizations_test

import (
	"encoding/json"
	"testing"

	"IdentityX/gen/errs"
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"
	"lib/testing/apitest"
)

type Organizations struct{ identityxtest.Suite }

func TestOrganizations(t *testing.T) { apitest.Run(t, new(Organizations)) }

func (s *Organizations) BeforeAll() {
	s.Admin("admin@example.com")
	s.Person("ana@example.com")
}

// People and organizations take their handles from the same names.
func (s *Organizations) TestSlugOfAPersonIsTaken() {
	ana := s.ClientAs("ana@example.com")

	profile := models.UpsertProfileInput{Handle: new(models.Handle("jane")), Profile: json.RawMessage(`{}`)}
	_, problem := ana.UpsertPlatformProfile(ana.ID, profile)
	s.NoProblem(problem)

	org := models.CreateOrganizationInput{Name: "Jane", Slug: "jane"}
	_, problem = ana.CreateOrganization(org)
	s.IsProblem(problem, errs.ErrOrgSlugTaken)
}
