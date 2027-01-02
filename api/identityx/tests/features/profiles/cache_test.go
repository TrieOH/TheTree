package profiles_test

import (
	"encoding/json"

	"IdentityX/models"
)

func (s *Profiles) TestPublicProfileIsCached() {
	ana := s.Seed.Person("ana")
	s.Seed.Profile(ana, models.ProfileVisibilityPublic)
	anyone := s.Nobody()

	_, problem := anyone.GetPlatformProfile(ana.ID)
	s.NoProblem(problem)
	s.IsCached(anyone.LastResponse())

	_, problem = anyone.GetProfileByHandle("ana")
	s.NoProblem(problem)
	s.IsCached(anyone.LastResponse())
}

// Only some people may read it, and the edge doesn't know who is asking.
func (s *Profiles) TestPrivateProfileIsNotCached() {
	ana := s.Seed.Person("ana")
	s.Seed.Profile(ana, models.ProfileVisibilityPrivate)

	_, problem := ana.GetPlatformProfile(ana.ID)
	s.NoProblem(problem)
	s.NotCached(ana.LastResponse())

	_, problem = ana.GetProfileByHandle("ana")
	s.NoProblem(problem)
	s.NotCached(ana.LastResponse())
}

func (s *Profiles) TestPrivateUserIsNotCached() {
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	ana := s.Seed.User("ana", shop)
	s.Seed.Profile(ana, models.ProfileVisibilityPrivate)

	_, problem := ana.GetProjectProfile(shop.ID, ana.ID)
	s.NoProblem(problem)
	s.NotCached(ana.LastResponse())

	_, problem = ana.GetProfileByHandle("ana")
	s.NoProblem(problem)
	s.NotCached(ana.LastResponse())
}

func (s *Profiles) TestPublicOrganizationIsCached() {
	s.Seed.PublicOrg("acme", s.Seed.Person("ana"))
	anyone := s.Nobody()

	_, problem := anyone.GetProfileByHandle("acme")
	s.NoProblem(problem)
	s.IsCached(anyone.LastResponse())

	_, problem = anyone.ListPublicOrgProjects("acme")
	s.NoProblem(problem)
	s.IsCached(anyone.LastResponse())
}

func (s *Profiles) TestPrivateOrganizationIsNotCached() {
	ana := s.Seed.Person("ana")
	s.Seed.Org("acme", ana)

	_, problem := ana.GetProfileByHandle("acme")
	s.NoProblem(problem)
	s.NotCached(ana.LastResponse())

	_, problem = ana.ListPublicOrgProjects("acme")
	s.NoProblem(problem)
	s.NotCached(ana.LastResponse())
}

func (s *Profiles) TestHidingAProfilePurgesItsPages() {
	ana := s.Seed.Person("ana")
	s.Seed.Profile(ana, models.ProfileVisibilityPublic)

	anyone := s.Nobody()
	_, problem := anyone.GetPlatformProfile(ana.ID)
	s.NoProblem(problem)
	byIDRes := anyone.LastResponse()

	_, problem = anyone.GetProfileByHandle("ana")
	s.NoProblem(problem)
	byHandleRes := anyone.LastResponse()

	body := models.UpsertProfileInput{
		Visibility: new(models.ProfileVisibilityPrivate),
		Profile:    json.RawMessage(`{}`),
	}
	_, problem = ana.UpsertPlatformProfile(ana.ID, body)
	s.NoProblem(problem)
	updateRes := ana.LastResponse()

	s.IsPurgedBy(byIDRes, updateRes)
	s.IsPurgedBy(byHandleRes, updateRes)
}

func (s *Profiles) TestChangingASchemaPurgesItsPage() {
	admin := s.Seed.SuperAdmin("admin")
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	anyone := s.Nobody()
	body := models.UpsertProfileSchemaInput{Schema: json.RawMessage(`{"type": "object"}`), Active: true}
	_, problem := owner.UpsertProjectProfileSchema(shop.ID, body)
	s.NoProblem(problem)

	_, problem = anyone.GetPlatformProfileSchema()
	s.NoProblem(problem)
	platformRes := anyone.LastResponse()

	_, problem = anyone.GetProjectProfileSchema(shop.ID)
	s.NoProblem(problem)
	projectRes := anyone.LastResponse()

	body.Schema = json.RawMessage(`{"type": "object", "required": ["city"]}`)
	_, problem = admin.UpsertPlatformProfileSchema(body)
	s.NoProblem(problem)
	s.IsPurgedBy(platformRes, admin.LastResponse())

	_, problem = owner.UpsertProjectProfileSchema(shop.ID, body)
	s.NoProblem(problem)
	s.IsPurgedBy(projectRes, owner.LastResponse())
}
