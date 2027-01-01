package profiles_test

import (
	"uuid"

	"IdentityX/gen/openapi"
	"IdentityX/models"
)

// What somebody may not see is left out, like what doesn't exist.
func (s *Profiles) TestBatchOfPeople() {
	ana := s.Seed.Person("ana")
	bia := s.Seed.Person("bia")
	leo := s.Seed.User("leo", s.Seed.Project("shop", ana))
	s.Seed.Profile(ana, models.ProfileVisibilityPrivate)
	s.Seed.Profile(bia, models.ProfileVisibilityPublic)
	s.Seed.Profile(leo, models.ProfileVisibilityPublic)
	body := openapi.BatchGetProfilesRequest{ActorIds: []uuid.UUID{ana.ID, bia.ID, leo.ID, uuid.New()}}

	profiles, problem := s.Nobody().BatchGetPlatformProfiles(body)
	s.NoProblem(problem)
	s.Equal(len(profiles), 1)
	s.Equal(profiles[0].ActorID, bia.ID)
}

func (s *Profiles) TestBatchOfUsers() {
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	ana := s.Seed.User("ana", shop)
	bia := s.Seed.User("bia", shop)
	s.Seed.Profile(ana, models.ProfileVisibilityPrivate)
	s.Seed.Profile(bia, models.ProfileVisibilityPublic)
	body := openapi.BatchGetProfilesRequest{ActorIds: []uuid.UUID{ana.ID, bia.ID, uuid.New()}}

	profiles, problem := s.Nobody().BatchGetProjectProfiles(shop.ID, body)
	s.NoProblem(problem)
	s.Equal(len(profiles), 1)
	s.Equal(profiles[0].ActorID, bia.ID)
}
