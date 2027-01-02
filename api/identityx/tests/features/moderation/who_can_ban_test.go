package moderation_test

import (
	"uuid"

	"IdentityX/gen/client"
	"IdentityX/gen/errs"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/authz"
)

func (s *Moderation) TestBanningAProject() {
	owner, admin, support := s.Seed.Person("owner"), s.Seed.Admin("admin"), s.Seed.Support("support")
	shop := s.Seed.Project("shop", owner)
	user := s.Seed.User("user", shop)

	_, problem := owner.BanProject(shop.ID, why)
	s.IsProblem(problem, authz.ErrInsufficientRole)
	_, problem = support.BanProject(shop.ID, why)
	s.IsProblem(problem, authz.ErrInsufficientRole)
	_, problem = user.BanProject(shop.ID, why)
	s.IsProblem(problem, errs.ErrPlatformOnly)
	_, problem = admin.BanProject(uuid.New(), why)
	s.IsProblem(problem, errs.ErrProjectNotFound)
	_, problem = admin.GetProjectBan(shop.ID)
	s.IsProblem(problem, errs.ErrBanNotFound)

	ban, problem := admin.BanProject(shop.ID, why)
	s.NoProblem(problem)
	s.Equal(ban.Kind, models.BanOfProject)
	_, problem = admin.BanProject(shop.ID, why)
	s.IsProblem(problem, errs.ErrAlreadyBanned)
	problem = owner.UnbanProject(shop.ID)
	s.IsProblem(problem, authz.ErrInsufficientRole)
}

func (s *Moderation) TestBanningAnAccount() {
	boss, admin, support := s.Seed.SuperAdmin("boss"), s.Seed.Admin("admin"), s.Seed.Support("support")
	owner, ana := s.Seed.Person("owner"), s.Seed.Person("ana")
	user := s.Seed.User("user", s.Seed.Project("shop", owner))

	_, problem := owner.BanPlatformUser(ana.ID, why)
	s.IsProblem(problem, authz.ErrInsufficientRole)
	_, problem = support.BanPlatformUser(ana.ID, why)
	s.IsProblem(problem, authz.ErrInsufficientRole)
	_, problem = admin.BanPlatformUser(boss.ID, why)
	s.IsProblem(problem, errs.ErrNotBannable)
	_, problem = admin.BanPlatformUser(admin.ID, why)
	s.IsProblem(problem, errs.ErrNotBannable)
	// The users of a project are its own to ban.
	_, problem = admin.BanPlatformUser(user.ID, why)
	s.IsProblem(problem, errs.ErrNotBannable)
	bans, problem := admin.ListBans()
	s.NoProblem(problem)
	s.Equal(len(bans), 0)
	s.Jobs.Work(s)
	s.Mail.Empty(s)

	ban, problem := admin.BanPlatformUser(ana.ID, why)
	s.NoProblem(problem)
	s.Equal(ban.Kind, models.BanOfUser)
	s.Equal(ban.ActorID, &ana.ID)
}

func (s *Moderation) TestBanningAUser() {
	admin, owner, member := s.Seed.Admin("admin"), s.Seed.Person("owner"), s.Seed.Person("member")
	shop := s.Seed.Project("shop", owner, member)
	user := s.Seed.User("user", shop)
	body := models.CreateActorInput{AuthMethod: models.APIKeyAuthMethod, Type: models.ServiceActorType}
	service, problem := owner.CreateActor(shop.ID, body)
	s.NoProblem(problem)

	_, problem = admin.BanProjectUser(shop.ID, user.ID, why)
	s.IsProblem(problem, authz.ErrInsufficientRole)
	_, problem = member.BanProjectUser(shop.ID, user.ID, why)
	s.IsProblem(problem, authz.ErrInsufficientRole)
	// A member has an account on the platform, and isn't a user of the project.
	_, problem = owner.BanProjectUser(shop.ID, member.ID, why)
	s.IsProblem(problem, errs.ErrActorNotFound)
	_, problem = owner.BanProjectUser(shop.ID, service.ID, why)
	s.IsProblem(problem, errs.ErrNotBannable)

	_, problem = owner.BanProjectUser(shop.ID, user.ID, why)
	s.NoProblem(problem)
	_, problem = owner.BanProjectUser(shop.ID, user.ID, why)
	s.IsProblem(problem, errs.ErrAlreadyBanned)
	problem = admin.UnbanProjectUser(shop.ID, user.ID)
	s.IsProblem(problem, authz.ErrInsufficientRole)
	problem = owner.UnbanProjectUser(shop.ID, user.ID)
	s.NoProblem(problem)
	problem = owner.UnbanProjectUser(shop.ID, user.ID)
	s.IsProblem(problem, errs.ErrBanNotFound)
}

func (s *Moderation) TestABanNeedsAReason() {
	admin := s.Seed.Admin("admin")
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))

	_, problem := admin.BanProject(shop.ID, client.BanRequest{Reason: " \n "})
	s.IsProblem(problem, errs.ErrBanReasonRequired)
}

// Each place lists its own, and a project doesn't learn who banned it.
func (s *Moderation) TestWhoSeesTheBans() {
	admin, owner, ana := s.Seed.Admin("admin"), s.Seed.Person("owner"), s.Seed.Person("ana")
	shop := s.Seed.Project("shop", owner)
	user := s.Seed.User("user", shop)
	_, problem := owner.BanProjectUser(shop.ID, user.ID, why)
	s.NoProblem(problem)
	_, problem = admin.BanPlatformUser(ana.ID, why)
	s.NoProblem(problem)
	_, problem = admin.BanProject(shop.ID, why)
	s.NoProblem(problem)

	_, problem = owner.ListBans()
	s.IsProblem(problem, authz.ErrInsufficientRole)
	platform, problem := admin.ListBans()
	s.NoProblem(problem)
	s.Equal(len(platform), 2)
	s.Equal(platform[0].ProjectID, &shop.ID)
	s.Equal(platform[1].ActorID, &ana.ID)
	project, problem := owner.ListProjectUserBans(shop.ID)
	s.NoProblem(problem)
	s.Equal(len(project), 1)
	s.Equal(project[0].ActorID, &user.ID)

	ban, problem := owner.GetProjectBan(shop.ID)
	s.NoProblem(problem)
	s.Equal(ban.BannedBy, (*uuid.UUID)(nil))
	ban, problem = admin.GetProjectBan(shop.ID)
	s.NoProblem(problem)
	s.Equal(ban.BannedBy, &admin.ID)
}
