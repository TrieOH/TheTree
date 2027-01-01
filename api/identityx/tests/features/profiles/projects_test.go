package profiles_test

import (
	"IdentityX/gen/errs"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/types"
)

// The projects that a profile shows.

func (s *Profiles) TestProjectsOfAPublicOrganization() {
	ana := s.Seed.Person("ana")
	acme := s.Seed.PublicOrg("acme", ana)
	body := models.CreateProjectInput{
		Name: "Shop", BrandSlug: "shop", OrganizationID: &acme.ID,
		LogoURL: new(types.Image("https://cdn.example.com/logo.png")),
	}
	shop, problem := ana.CreateProject(body)
	s.NoProblem(problem)
	anyone := s.Nobody()

	projects, problem := anyone.ListPublicOrgProjects("acme")
	s.NoProblem(problem)
	s.Equal(len(projects), 1)
	s.Equal(projects[0].ID, shop.ID)
	s.Equal(projects[0].Name, "Shop")
	s.Equal(projects[0].LogoURL, new("https://cdn.example.com/logo.png"))

	res := anyone.LastResponse()
	s.HasNoField(res, "metadata")
	s.HasNoField(res, "domain_token")
	s.HasNoField(res, "owner_id")
}

func (s *Profiles) TestProjectsOfAPrivateOrganization() {
	ana := s.Seed.Person("ana")
	eva := s.Seed.Person("eva")
	s.Seed.OrgProject("shop", ana, s.Seed.Org("acme", ana))

	projects, problem := ana.ListPublicOrgProjects("acme")
	s.NoProblem(problem)
	s.Equal(len(projects), 1)

	_, problem = eva.ListPublicOrgProjects("acme")
	s.IsProblem(problem, errs.ErrProfileNotFound)
}

// A person's projects are hidden until they choose to show them.
func (s *Profiles) TestProjectsOfAPerson() {
	ana := s.Seed.Person("ana")
	s.Seed.Profile(ana, models.ProfileVisibilityPublic)
	s.Seed.Project("shop", ana)

	projects, problem := s.Nobody().ListPublicOrgProjects("ana")
	s.NoProblem(problem)
	s.Equal(len(projects), 0)
}

func (s *Profiles) TestProjectsOfNobody() {
	ana := s.Seed.Person("ana")

	_, problem := ana.ListPublicOrgProjects("nobody")
	s.IsProblem(problem, errs.ErrProfileNotFound)
}
