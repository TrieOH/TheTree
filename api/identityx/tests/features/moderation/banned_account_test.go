package moderation_test

import (
	"time"

	"IdentityX/gen/client"
	"IdentityX/gen/errs"
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"
)

func (s *Moderation) TestABanEndsTheSessions() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	user := s.Seed.User("user", shop)
	session, problem := user.LogIn()
	s.NoProblem(problem)

	_, problem = owner.BanProjectUser(shop.ID, user.ID, why)
	s.NoProblem(problem)
	s.emailed(user, "Your shop account was banned", why.Reason, "contact@idx.test")
	s.isOver(session)

	// For good: lifting the ban brings none back.
	problem = owner.UnbanProjectUser(shop.ID, user.ID)
	s.NoProblem(problem)
	s.emailed(user, "Your shop account is open again")
	s.isOver(session)
	s.DB.TimePasses(s, time.Second) // a token only has the second it was made in
	session, problem = user.LogIn()
	s.NoProblem(problem)
	_, problem = s.SignedIn(session).GetIntrospect()
	s.NoProblem(problem)
	_, problem = s.Nobody().PostRefresh(session.RefreshToken)
	s.NoProblem(problem)
}

// A login that read the database before the ban was there gets its tokens
// after. They look newer than the ban, and are over all the same.
func (s *Moderation) TestASessionNewerThanTheBan() {
	admin, owner := s.Seed.Admin("admin"), s.Seed.Person("owner")
	shop, blog := s.Seed.Project("shop", owner), s.Seed.Project("blog", owner)
	ana, leo := s.Seed.User("ana", shop), s.Seed.User("leo", blog)
	ofAna, problem := ana.LogIn()
	s.NoProblem(problem)
	ofLeo, problem := leo.LogIn()
	s.NoProblem(problem)

	_, problem = owner.BanProjectUser(shop.ID, ana.ID, why)
	s.NoProblem(problem)
	_, problem = admin.BanProject(blog.ID, why)
	s.NoProblem(problem)
	s.DB.TimePasses(s, time.Hour) // for the ban, and not for the tokens
	s.isOver(ofAna)
	s.isOver(ofLeo)

	problem = owner.UnbanProjectUser(shop.ID, ana.ID)
	s.NoProblem(problem)
	problem = admin.UnbanProject(blog.ID)
	s.NoProblem(problem)
	s.isOver(ofAna)
	s.isOver(ofLeo)
}

// Only who proves that the account is theirs hears of the ban.
func (s *Moderation) TestEveryWayInIsRefused() {
	google := s.WithGoogle(s.Config())
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.GoogleLogin(shop)
	user := s.Seed.User("user", shop)
	google.As("user", "user@example.com")
	_, problem := s.SignInWithGoogle(shop)
	s.NoProblem(problem)
	_, problem = owner.BanProjectUser(shop.ID, user.ID, why)
	s.NoProblem(problem)

	_, problem = user.LogIn()
	s.IsProblem(problem, banned)
	s.JSONEqual(problem.Extensions["reason"], `"Broke the rules."`)
	_, problem = s.SignInWithGoogle(shop)
	s.IsProblem(problem, banned)
	wrong := models.IDXLoginInput{Email: "user@example.com", Password: "Wr0ngPassword!"}
	_, problem = s.Nobody().PostLogin(wrong, client.PostLoginParams{ProjectID: &shop.ID})
	s.IsProblem(problem, errs.ErrInvalidCredentials)
}

func (s *Moderation) TestTheSupportOfTheProjectAnswers() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	user := s.Seed.User("user", shop)
	support := models.UpdateProjectInput{SupportEmail: new("help@example.com")}
	_, problem := owner.UpdateProject(shop.ID, support)
	s.NoProblem(problem)

	_, problem = owner.BanProjectUser(shop.ID, user.ID, why)
	s.NoProblem(problem)
	s.emailed(user, "Your shop account was banned", "help@example.com")
	_, problem = user.LogIn()
	s.IsProblem(problem, &errs.AccountBannedError{Reason: why.Reason, ContactEmail: "help@example.com"})
}

// Whoever a project bans still has the rest of IdentityX.
func (s *Moderation) TestABanIsOnlyOfItsProject() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	user := s.Seed.User("ana", shop)
	_, problem := owner.BanProjectUser(shop.ID, user.ID, why)
	s.NoProblem(problem)

	register := models.IDXRegisterInput{Email: "ana@example.com", Password: identityxtest.Password}
	problem = s.Nobody().PostRegister(register)
	s.NoProblem(problem)
}

// isOver checks that a session is no longer one, and can't go on.
func (s *Moderation) isOver(session models.UserTokensOutput) {
	s.Helper()
	_, problem := s.SignedIn(session).GetIntrospect()
	s.IsProblem(problem, errs.ErrTokenRevoked)
	_, problem = s.Nobody().PostRefresh(session.RefreshToken)
	s.IsProblem(problem, errs.ErrTokenRevoked)
}
