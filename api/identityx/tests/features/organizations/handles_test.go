package organizations_test

import (
	"encoding/json"

	"IdentityX/gen/errs"
	"IdentityX/models"
)

// People and organizations take their handles from the same names.
func (s *Organizations) TestSlugOfAPersonIsTaken() {
	ana := s.Seed.Person("ana")

	profile := models.UpsertProfileInput{Handle: new(models.Handle("jane")), Profile: json.RawMessage(`{}`)}
	_, problem := ana.UpsertPlatformProfile(ana.ID, profile)
	s.NoProblem(problem)

	org := models.CreateOrganizationInput{Name: "Jane", Slug: "jane"}
	_, problem = ana.CreateOrganization(org)
	s.IsProblem(problem, errs.ErrOrgSlugTaken)
}
