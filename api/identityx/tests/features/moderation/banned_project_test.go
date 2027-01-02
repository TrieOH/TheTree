package moderation_test

import (
	"strings"

	"IdentityX/gen/client"
	"IdentityX/gen/errs"
	"IdentityX/models"
)

// Nobody gets in, and the sessions are over for good.
func (s *Moderation) TestABannedProjectIsClosed() {
	google := s.WithGoogle(s.Config())
	admin, owner := s.Seed.Admin("admin"), s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.GoogleLogin(shop)
	user, server := s.Seed.User("user", shop), s.Seed.Server(shop, owner)
	_, problem := server.GetIntrospect()
	s.NoProblem(problem)

	_, problem = admin.BanProject(shop.ID, why)
	s.NoProblem(problem)
	s.emailed(owner, "Your project shop was banned", why.Reason, "contact@idx.test")
	_, problem = user.GetIntrospect()
	s.IsProblem(problem, errs.ErrTokenRevoked)
	_, problem = server.GetIntrospect()
	s.IsProblem(problem, errs.ErrInvalidAPIKey)
	problem = s.signUp("new@example.com", shop)
	s.IsProblem(problem, &errs.ProjectBannedError{})
	google.As("new", "new@example.com")
	_, problem = s.SignInWithGoogle(shop)
	s.IsProblem(problem, &errs.ProjectBannedError{})
	// Its owner isn't banned.
	_, problem = owner.GetProject(shop.ID)
	s.NoProblem(problem)

	problem = admin.UnbanProject(shop.ID)
	s.NoProblem(problem)
	s.emailed(owner, "Your project shop is open again")
	_, problem = server.GetIntrospect()
	s.NoProblem(problem)
	_, problem = user.GetIntrospect()
	s.IsProblem(problem, errs.ErrTokenRevoked)
	_, problem = user.LogIn()
	s.NoProblem(problem)
}

func (s *Moderation) TestABannedProjectIsHidden() {
	admin, owner := s.Seed.Admin("admin"), s.Seed.Person("owner")
	s.Seed.Profile(owner, models.ProfileVisibilityPublic)
	shop := s.Seed.Project("shop", owner)
	_, problem := owner.UpdateProject(shop.ID, models.UpdateProjectInput{ShowOnProfile: new(true)})
	s.NoProblem(problem)
	s.Equal(s.listed(), []string{"shop"})
	s.Equal(s.shownBy("owner"), []string{"shop"})
	anyone := s.Nobody()
	_, problem = anyone.ListListedProjects()
	s.NoProblem(problem)
	page := anyone.LastResponse()

	_, problem = admin.BanProject(shop.ID, why)
	s.NoProblem(problem)
	s.IsPurgedBy(page, admin.LastResponse())
	s.Equal(s.listed(), []string{})
	s.Equal(s.shownBy("owner"), []string{})
	_, problem = s.Nobody().GetListedProject(shop.ID)
	s.IsProblem(problem, errs.ErrProjectNotFound)

	problem = admin.UnbanProject(shop.ID)
	s.NoProblem(problem)
	s.Equal(s.listed(), []string{"shop"})
	s.Equal(s.shownBy("owner"), []string{"shop"})
}

func (s *Moderation) TestTheOwnerIsNotified() {
	admin, owner := s.Seed.Admin("admin"), s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	_, problem := admin.BanProject(shop.ID, why)
	s.NoProblem(problem)

	kind := new(models.NotificationProjectBanned)
	told, problem := owner.ListMyNotifications(client.ListMyNotificationsParams{Kind: kind})
	s.NoProblem(problem)
	s.Equal(len(told.Items), 1)
	s.Equal(strings.Contains(string(told.Items[0].Payload), why.Reason), true)
}

// Its users take their data and leave, and do nothing else.
func (s *Moderation) TestLeavingABannedProject() {
	admin := s.Seed.Admin("admin")
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	user := s.Seed.User("user", shop)
	_, problem := admin.BanProject(shop.ID, why)
	s.NoProblem(problem)

	_, problem = user.LogIn()
	s.IsProblem(problem, &errs.ProjectBannedError{})
	leaving := client.New(s.As(strings.Trim(string(problem.Extensions["data_access_token"]), `"`)))
	export, problem := leaving.GetMyDataExport()
	s.NoProblem(problem)
	s.Equal(export.Actor.Email, new("user@example.com"))
	_, problem = leaving.ListMyNotifications()
	s.IsProblem(problem, errs.ErrInvalidToken)
	problem = leaving.PostDeactivate(client.DeactivateAccountRequest{})
	s.NoProblem(problem)
}

// Whoever the project itself banned doesn't even get that, not with a token
// from before either.
func (s *Moderation) TestABannedUserOfABannedProject() {
	admin, owner := s.Seed.Admin("admin"), s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	user := s.Seed.User("user", shop)
	_, problem := admin.BanProject(shop.ID, why)
	s.NoProblem(problem)
	_, problem = user.LogIn()
	s.IsProblem(problem, &errs.ProjectBannedError{})
	leaving := client.New(s.As(strings.Trim(string(problem.Extensions["data_access_token"]), `"`)))

	_, problem = owner.BanProjectUser(shop.ID, user.ID, why)
	s.NoProblem(problem)
	_, problem = leaving.GetMyDataExport()
	s.IsProblem(problem, errs.ErrInvalidToken)
	_, problem = user.LogIn()
	s.IsProblem(problem, banned)
}

// listed is the names of the projects in the public directory.
func (s *Moderation) listed() []string {
	s.Helper()
	directory, problem := s.Nobody().ListListedProjects()
	s.NoProblem(problem)
	names := make([]string, 0, len(directory.Items))
	for _, project := range directory.Items {
		names = append(names, project.Name)
	}
	return names
}

// shownBy is the names of the projects that a profile shows.
func (s *Moderation) shownBy(handle string) []string {
	s.Helper()
	projects, problem := s.Nobody().ListPublicOrgProjects(handle)
	s.NoProblem(problem)
	names := make([]string, 0, len(projects))
	for _, project := range projects {
		names = append(names, project.Name)
	}
	return names
}
