package profiles_test

import (
	"encoding/json"
	"strings"
	"uuid"

	"IdentityX/gen/client"
	"IdentityX/gen/errs"
	"IdentityX/gen/openapi"
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"
)

func (s *Profiles) TestPersonStartsPrivateAndStaysAsTheySay() {
	ana := s.Seed.Person("ana")
	body := models.UpsertProfileInput{Profile: json.RawMessage(`{}`)}

	profile, problem := ana.UpsertPlatformProfile(ana.ID, body)
	s.NoProblem(problem)
	s.Equal(profile.Visibility, models.ProfileVisibilityPrivate)

	body.Visibility = new(models.ProfileVisibilityPublic)
	profile, problem = ana.UpsertPlatformProfile(ana.ID, body)
	s.NoProblem(problem)
	s.Equal(profile.Visibility, models.ProfileVisibilityPublic)

	body.Visibility = nil
	profile, problem = ana.UpsertPlatformProfile(ana.ID, body)
	s.NoProblem(problem)
	s.Equal(profile.Visibility, models.ProfileVisibilityPublic)
}

func (s *Profiles) TestUserStartsPublicAndStaysAsTheySay() {
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	ana := s.Seed.User("ana", shop)
	body := models.UpsertProfileInput{Profile: json.RawMessage(`{}`)}

	profile, problem := ana.UpsertProjectProfile(shop.ID, ana.ID, body)
	s.NoProblem(problem)
	s.Equal(profile.Visibility, models.ProfileVisibilityPublic)

	body.Visibility = new(models.ProfileVisibilityPrivate)
	profile, problem = ana.UpsertProjectProfile(shop.ID, ana.ID, body)
	s.NoProblem(problem)
	s.Equal(profile.Visibility, models.ProfileVisibilityPrivate)

	body.Visibility = nil
	profile, problem = ana.UpsertProjectProfile(shop.ID, ana.ID, body)
	s.NoProblem(problem)
	s.Equal(profile.Visibility, models.ProfileVisibilityPrivate)
}

// A private profile of a person.

func (s *Profiles) TestOutsidersDontSeeAPrivateProfile() {
	ana := s.Seed.Person("ana")
	eva := s.Seed.Person("eva")
	s.Seed.Profile(ana, models.ProfileVisibilityPrivate)

	s.doesntSee(s.Nobody(), ana)
	s.doesntSee(eva.Client, ana)
}

func (s *Profiles) TestPersonSeesTheirPrivateProfile() {
	ana := s.Seed.Person("ana")
	s.Seed.Profile(ana, models.ProfileVisibilityPrivate)

	s.sees(ana.Client, ana)
}

func (s *Profiles) TestOrganizationMembersSeeAPrivateProfile() {
	ana := s.Seed.Person("ana")
	bia := s.Seed.Person("bia")
	s.Seed.Org("acme", ana, bia)
	s.Seed.Profile(ana, models.ProfileVisibilityPrivate)

	s.sees(bia.Client, ana)
}

func (s *Profiles) TestProjectMembersSeeAPrivateProfile() {
	ana := s.Seed.Person("ana")
	bia := s.Seed.Person("bia")
	s.Seed.Project("shop", ana, bia)
	s.Seed.Profile(ana, models.ProfileVisibilityPrivate)

	s.sees(bia.Client, ana)
}

// Ana is only in the project, and bia only in its organization.
func (s *Profiles) TestMembersOfAProjectsOrganizationSeeAPrivateProfile() {
	ana := s.Seed.Person("ana")
	bia := s.Seed.Person("bia")
	acme := s.Seed.Org("acme", bia)
	s.Seed.OrgProject("shop", bia, acme, ana)
	s.Seed.Profile(ana, models.ProfileVisibilityPrivate)

	s.sees(bia.Client, ana)
}

// sees reads somebody's profile in every way there is.
func (s *Profiles) sees(who *client.Client, ana *identityxtest.Person) {
	s.Helper()
	profile, problem := who.GetPlatformProfile(ana.ID)
	s.NoProblem(problem)
	s.Equal(profile.ActorID, ana.ID)

	byHandle, problem := who.GetProfileByHandle(ana.Name)
	s.NoProblem(problem)
	s.Equal(byHandle.ActorID, &ana.ID)

	batch, problem := who.BatchGetPlatformProfiles(openapi.BatchGetProfilesRequest{ActorIds: []uuid.UUID{ana.ID}})
	s.NoProblem(problem)
	s.Equal(len(batch), 1)
	s.Equal(batch[0].ActorID, ana.ID)
}

func (s *Profiles) doesntSee(who *client.Client, ana *identityxtest.Person) {
	s.Helper()
	_, problem := who.GetPlatformProfile(ana.ID)
	s.IsProblem(problem, errs.ErrProfileNotFound)

	_, problem = who.GetProfileByHandle(ana.Name)
	s.IsProblem(problem, errs.ErrProfileNotFound)

	batch, problem := who.BatchGetPlatformProfiles(openapi.BatchGetProfilesRequest{ActorIds: []uuid.UUID{ana.ID}})
	s.NoProblem(problem)
	s.Equal(len(batch), 0)
}

// A private profile of a project's user.

func (s *Profiles) TestOutsidersDontSeeAPrivateUser() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	ana := s.Seed.User("ana", shop)
	s.Seed.Profile(ana, models.ProfileVisibilityPrivate)

	eva := s.Seed.Person("eva")
	anotherUser := s.Seed.User("leo", shop)
	anotherServer := s.Seed.Server(s.Seed.Project("bank", owner), owner)

	s.doesntSeeUser(s.Nobody(), shop, ana)
	s.doesntSeeUser(eva.Client, shop, ana)
	s.doesntSeeUser(anotherUser.Client, shop, ana)
	s.doesntSeeUser(anotherServer, shop, ana)
}

func (s *Profiles) TestUserSeesTheirPrivateProfile() {
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	ana := s.Seed.User("ana", shop)
	s.Seed.Profile(ana, models.ProfileVisibilityPrivate)

	s.seesUser(ana.Client, shop, ana)
}

func (s *Profiles) TestProjectMembersSeeAPrivateUser() {
	bia := s.Seed.Person("bia")
	shop := s.Seed.Project("shop", s.Seed.Person("owner"), bia)
	ana := s.Seed.User("ana", shop)
	s.Seed.Profile(ana, models.ProfileVisibilityPrivate)

	s.seesUser(bia.Client, shop, ana)
}

func (s *Profiles) TestMembersOfAProjectsOrganizationSeeAPrivateUser() {
	owner := s.Seed.Person("owner")
	bia := s.Seed.Person("bia")
	acme := s.Seed.Org("acme", owner, bia)
	shop := s.Seed.OrgProject("shop", owner, acme)
	ana := s.Seed.User("ana", shop)
	s.Seed.Profile(ana, models.ProfileVisibilityPrivate)

	s.seesUser(bia.Client, shop, ana)
}

func (s *Profiles) TestProjectsServerSeesAPrivateUser() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	ana := s.Seed.User("ana", shop)
	s.Seed.Profile(ana, models.ProfileVisibilityPrivate)

	s.seesUser(s.Seed.Server(shop, owner), shop, ana)
}

// seesUser is sees, for a user of a project.
func (s *Profiles) seesUser(who *client.Client, project models.Project, ana *identityxtest.Person) {
	s.Helper()
	profile, problem := who.GetProjectProfile(project.ID, ana.ID)
	s.NoProblem(problem)
	s.Equal(profile.ActorID, ana.ID)

	byHandle, problem := who.GetProfileByHandle(ana.Name)
	s.NoProblem(problem)
	s.Equal(byHandle.ActorID, &ana.ID)

	batch, problem := who.BatchGetProjectProfiles(project.ID, openapi.BatchGetProfilesRequest{ActorIds: []uuid.UUID{ana.ID}})
	s.NoProblem(problem)
	s.Equal(len(batch), 1)
	s.Equal(batch[0].ActorID, ana.ID)
}

func (s *Profiles) doesntSeeUser(who *client.Client, project models.Project, ana *identityxtest.Person) {
	s.Helper()
	_, problem := who.GetProjectProfile(project.ID, ana.ID)
	s.IsProblem(problem, errs.ErrProfileNotFound)

	_, problem = who.GetProfileByHandle(ana.Name)
	s.IsProblem(problem, errs.ErrProfileNotFound)

	batch, problem := who.BatchGetProjectProfiles(project.ID, openapi.BatchGetProfilesRequest{ActorIds: []uuid.UUID{ana.ID}})
	s.NoProblem(problem)
	s.Equal(len(batch), 0)
}

// Postgres puts visible_actors inside of the query, so it only looks at the
// actor asked for. A small change to the function, like VOLATILE or a second
// statement, would make it list every visible actor first, and nothing else
// would tell.
func (s *Profiles) TestVisibleActorsIsInlined() {
	lines := s.DB.All[string](s, `EXPLAIN SELECT v.id FROM visible_actors($1, NULL, 'human') v WHERE v.id = $2`, uuid.New(), uuid.New())
	plan := strings.Join(lines, "\n")
	if strings.Contains(plan, "Function Scan") {
		s.Errorf("visible_actors runs on its own, for every actor:\n%s", plan)
	}
}
