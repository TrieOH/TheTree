package profiles_test

import (
	"encoding/json"

	"IdentityX/gen/errs"
	"IdentityX/gen/openapi"
	"IdentityX/models"
)

// People and organizations take their handles from the same names.
func (s *Profiles) TestHandleOfAnOrganizationIsTaken() {
	ana := s.Seed.Person("ana")
	s.Seed.Org("acme", ana)

	body := models.UpsertProfileInput{Handle: new(models.Handle("acme")), Profile: json.RawMessage(`{}`)}
	_, problem := ana.UpsertPlatformProfile(ana.ID, body)
	s.IsProblem(problem, errs.ErrHandleTaken)
}

func (s *Profiles) TestHandleOfAPerson() {
	ana := s.Seed.Person("ana")
	s.Seed.Profile(ana, models.ProfileVisibilityPublic)

	profile, problem := s.Nobody().GetProfileByHandle("ana")
	s.NoProblem(problem)
	s.Equal(profile.Kind, models.ProfileKindActor)
	s.Equal(profile.ActorID, &ana.ID)

	onlyPeople := openapi.GetProfileByHandleParams{Organization: new(false)}
	_, problem = s.Nobody().GetProfileByHandle("ana", onlyPeople)
	s.NoProblem(problem)

	onlyOrganizations := openapi.GetProfileByHandleParams{Organization: new(true)}
	_, problem = s.Nobody().GetProfileByHandle("ana", onlyOrganizations)
	s.IsProblem(problem, errs.ErrProfileNotFound)
}

func (s *Profiles) TestHandleOfAnOrganization() {
	acme := s.Seed.PublicOrg("acme", s.Seed.Person("ana"))

	profile, problem := s.Nobody().GetProfileByHandle("acme")
	s.NoProblem(problem)
	s.Equal(profile.Kind, models.ProfileKindOrganization)
	s.Equal(profile.OrganizationID, &acme.ID)

	onlyOrganizations := openapi.GetProfileByHandleParams{Organization: new(true)}
	_, problem = s.Nobody().GetProfileByHandle("acme", onlyOrganizations)
	s.NoProblem(problem)

	onlyPeople := openapi.GetProfileByHandleParams{Organization: new(false)}
	_, problem = s.Nobody().GetProfileByHandle("acme", onlyPeople)
	s.IsProblem(problem, errs.ErrProfileNotFound)
}

func (s *Profiles) TestOnlyMembersSeeAPrivateOrganization() {
	ana := s.Seed.Person("ana")
	eva := s.Seed.Person("eva")
	s.Seed.Org("acme", ana)

	_, problem := ana.GetProfileByHandle("acme")
	s.NoProblem(problem)

	_, problem = eva.GetProfileByHandle("acme")
	s.IsProblem(problem, errs.ErrProfileNotFound)

	_, problem = s.Nobody().GetProfileByHandle("acme")
	s.IsProblem(problem, errs.ErrProfileNotFound)
}

func (s *Profiles) TestHandleAvailability() {
	ana := s.Seed.Person("ana")
	s.Seed.Profile(ana, models.ProfileVisibilityPrivate)
	s.Seed.Org("acme", ana)

	for handle, available := range map[string]bool{
		"free":        true,
		"ana":         false, // a person's
		"acme":        false, // an organization's
		"admin":       false, // reserved
		"me":          false, // reserved
		"a":           false, // too short
		"Bad Handle!": false,
	} {
		got, problem := ana.CheckHandleAvailability(handle)
		s.NoProblem(problem)
		if got.Available != available {
			s.Errorf("%q is available: %v, want %v", handle, got.Available, available)
		}
	}
}
