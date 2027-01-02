package verification_test

import (
	"fmt"

	"IdentityX/gen/client"
	"IdentityX/gen/errs"
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/testclient"
	"github.com/TrieOH/ts/kit/types"
)

// A project that isn't verified takes 50 people.

func (s *Verification) TestAFullProjectTakesNobodyElse() {
	google := s.WithGoogle(s.Config())
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.GoogleLogin(shop)
	s.Seed.User("ana", shop)
	s.Seed.Users(shop, 49)
	toTheShop := client.PostRegisterParams{ProjectID: &shop.ID}

	register := models.IDXRegisterInput{Email: "leo@example.com", Password: identityxtest.Password}
	problem := s.Nobody().PostRegister(register, toTheShop)
	s.IsProblem(problem, errs.ErrSignUpsClosed)
	// It doesn't say that this one is taken.
	register.Email = "ana@example.com"
	problem = s.Nobody().PostRegister(register, toTheShop)
	s.IsProblem(problem, errs.ErrSignUpsClosed)
	google.As("leo", "leo@example.com")
	_, problem = s.SignInWithGoogle(shop)
	s.IsProblem(problem, errs.ErrSignUpsClosed)
	person := models.CreateActorInput{AuthMethod: models.APIKeyAuthMethod, Type: models.HumanActorType, Email: new(types.Email("leo@example.com"))}
	_, problem = owner.CreateActor(shop.ID, person)
	s.IsProblem(problem, errs.ErrSignUpsClosed)
	s.Equal(s.DB.Count(s, `actors WHERE project_id = $1`, shop.ID), 50)

	// A service isn't a person.
	service := models.CreateActorInput{AuthMethod: models.APIKeyAuthMethod, Type: models.ServiceActorType}
	_, problem = owner.CreateActor(shop.ID, service)
	s.NoProblem(problem)
}

func (s *Verification) TestAFullProjectStillSignsPeopleIn() {
	google := s.WithGoogle(s.Config())
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	s.Seed.GoogleLogin(shop)
	ana := s.Seed.User("ana", shop)
	s.Seed.Users(shop, 49)

	_, problem := ana.LogIn()
	s.NoProblem(problem)
	// Also in a new way.
	google.As("ana", "ana@example.com")
	_, problem = s.SignInWithGoogle(shop)
	s.NoProblem(problem)

	// The platform has no limit.
	register := models.IDXRegisterInput{Email: "leo@example.com", Password: identityxtest.Password}
	problem = s.Nobody().PostRegister(register)
	s.NoProblem(problem)
}

// Who is banned or left may come back, so their place is theirs until the
// account is deleted.
func (s *Verification) TestOnlyADeletedAccountMakesRoom() {
	google := s.WithGoogle(s.Config())
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.GoogleLogin(shop)
	ana, leo := s.Seed.User("ana", shop), s.Seed.User("leo", shop)
	s.Seed.Users(shop, 48)

	_, problem := owner.BanProjectUser(shop.ID, leo.ID, client.BanRequest{Reason: "Spam."})
	s.NoProblem(problem)
	problem = ana.PostDeactivate(client.DeactivateAccountRequest{})
	s.NoProblem(problem)
	google.As("bia", "bia@example.com")
	_, problem = s.SignInWithGoogle(shop)
	s.IsProblem(problem, errs.ErrSignUpsClosed)

	s.DB.TimePasses(s, 31*day)
	s.RunJob("purge_deactivated_actors")
	_, problem = s.SignInWithGoogle(shop)
	s.NoProblem(problem)
	google.As("eva", "eva@example.com")
	_, problem = s.SignInWithGoogle(shop)
	s.IsProblem(problem, errs.ErrSignUpsClosed)
}

func (s *Verification) TestASuperAdminsProjectHasTheLimit() {
	shop := s.Seed.Project("shop", s.Seed.SuperAdmin("boss"))
	s.Seed.Users(shop, 50)

	register := models.IDXRegisterInput{Email: "ana@example.com", Password: identityxtest.Password}
	problem := s.Nobody().PostRegister(register, client.PostRegisterParams{ProjectID: &shop.ID})
	s.IsProblem(problem, errs.ErrSignUpsClosed)
}

// A full project that is banned says that it's banned.
func (s *Verification) TestABanComesBeforeTheLimit() {
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	s.Seed.Users(shop, 50)
	_, problem := s.Seed.SuperAdmin("boss").BanProject(shop.ID, client.BanRequest{Reason: "Fraud."})
	s.NoProblem(problem)

	register := models.IDXRegisterInput{Email: "ana@example.com", Password: identityxtest.Password}
	problem = s.Nobody().PostRegister(register, client.PostRegisterParams{ProjectID: &shop.ID})
	s.IsProblem(problem, &errs.ProjectBannedError{})
}

func (s *Verification) TestTheOwnerHearsAt40People() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.Users(shop, 38)
	toTheShop := client.PostRegisterParams{ProjectID: &shop.ID}

	register := models.IDXRegisterInput{Email: "ana@example.com", Password: identityxtest.Password}
	problem := s.Nobody().PostRegister(register, toTheShop)
	s.NoProblem(problem)
	s.Jobs.Work(s)
	s.Equal(len(s.Mail.To(s, "owner@example.com")), 0)

	register.Email = "leo@example.com"
	problem = s.Nobody().PostRegister(register, toTheShop)
	s.NoProblem(problem)
	s.Jobs.Work(s)
	emails := s.Mail.To(s, "owner@example.com")
	s.Equal(len(emails), 1)
	s.Equal(emails[0].Subject, "Your project shop is reaching its limit of users")

	// And only then.
	register.Email = "bia@example.com"
	problem = s.Nobody().PostRegister(register, toTheShop)
	s.NoProblem(problem)
	s.Jobs.Work(s)
	s.Equal(len(s.Mail.To(s, "owner@example.com")), 1)
}

// One gets it, and the owner hears of it once.
func (s *Verification) TestManyPeopleWantTheLastPlace() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.Users(shop, 49)

	refused := s.AtOnce(15, func(i int) *testclient.Problem {
		email := types.Email(fmt.Sprintf("registered-%d@example.com", i))
		register := models.IDXRegisterInput{Email: email, Password: identityxtest.Password}
		return s.Nobody().PostRegister(register, client.PostRegisterParams{ProjectID: &shop.ID})
	}, func(i int) *testclient.Problem {
		email := new(types.Email(fmt.Sprintf("created-%d@example.com", i)))
		person := models.CreateActorInput{AuthMethod: models.APIKeyAuthMethod, Type: models.HumanActorType, Email: email}
		_, problem := owner.CreateActor(shop.ID, person)
		return problem
	}, func(int) *testclient.Problem {
		// It changes the same rows.
		contact := models.SetDataProtectionContactInput{Name: "Ana", Email: "privacy@example.com"}
		_, problem := owner.SetDataProtectionContact(shop.ID, contact)
		return problem
	})
	s.Equal(len(refused), 2*15-1)
	for _, problem := range refused {
		s.IsProblem(problem, errs.ErrSignUpsClosed)
	}
	s.Equal(s.DB.Count(s, `actors WHERE project_id = $1`, shop.ID), 50)

	s.Jobs.Work(s)
	s.Equal(len(s.Mail.To(s, "owner@example.com")), 1)
	s.Equal(s.told(owner, models.NotificationUserLimit), 1)
}
