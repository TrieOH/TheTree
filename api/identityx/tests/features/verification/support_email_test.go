package verification_test

import (
	"IdentityX/gen/client"
	"IdentityX/gen/errs"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpserver"
)

func (s *Verification) TestConfirmingTheSupportEmail() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	problem := owner.SendSupportEmailConfirmation(shop.ID)
	s.IsProblem(problem, errs.ErrSupportEmailNotSet)

	s.setSupportEmail(shop, owner, "help@example.com")
	link := s.supportEmailLink(shop, owner, "help@example.com")
	s.Equal(s.Mail.One(s).Links()[0], "https://idx.test/confirm-support-email?token="+link.Token)
	problem = s.Nobody().ConfirmSupportEmail(link)
	s.NoProblem(problem)
	project, problem := owner.GetProject(shop.ID)
	s.NoProblem(problem)
	s.Equal(project.SupportEmailConfirmedAt != nil, true)

	// Some people click twice, and a confirmed address gets no other link.
	problem = s.Nobody().ConfirmSupportEmail(link)
	s.NoProblem(problem)
	problem = owner.SendSupportEmailConfirmation(shop.ID)
	s.NoProblem(problem)
	s.Jobs.Work(s)
	s.Equal(len(s.Mail.All(s)), 1)

	// Nobody knows who clicked.
	log, problem := owner.ListProjectAuditLog(shop.ID, client.ListProjectAuditLogParams{Action: new(models.AuditProjectSupportEmailConfirmed)})
	s.NoProblem(problem)
	s.Equal(len(log.Items), 1)
	s.Equal(log.Items[0].ActorID == nil, true)
	s.Equal(log.Items[0].After == nil, true)
}

// A link proves who reads one address, and only while the project has it.
func (s *Verification) TestChangingTheSupportEmail() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.setSupportEmail(shop, owner, "old@example.com")
	oldLink := s.supportEmailLink(shop, owner, "old@example.com")

	s.setSupportEmail(shop, owner, "new@example.com")
	problem := s.Nobody().ConfirmSupportEmail(oldLink)
	s.IsProblem(problem, errs.ErrActionTokenInvalid)
	link := s.supportEmailLink(shop, owner, "new@example.com")
	problem = s.Nobody().ConfirmSupportEmail(link)
	s.NoProblem(problem)

	// The same address is still confirmed.
	s.setSupportEmail(shop, owner, "new@example.com")
	project, problem := owner.GetProject(shop.ID)
	s.NoProblem(problem)
	s.Equal(project.SupportEmailConfirmedAt != nil, true)

	// Another one isn't, nor is the first when it comes back.
	s.setSupportEmail(shop, owner, "other@example.com")
	problem = s.Nobody().ConfirmSupportEmail(link)
	s.IsProblem(problem, errs.ErrActionTokenUsed)
	s.setSupportEmail(shop, owner, "new@example.com")
	problem = s.Nobody().ConfirmSupportEmail(link)
	s.IsProblem(problem, errs.ErrActionTokenUsed)
	project, problem = owner.GetProject(shop.ID)
	s.NoProblem(problem)
	s.Equal(project.SupportEmailConfirmedAt == nil, true)
}

func (s *Verification) TestALinkThatDoesntConfirm() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.setSupportEmail(shop, owner, "help@example.com")

	problem := s.Nobody().ConfirmSupportEmail(client.ConfirmSupportEmailRequest{Token: "nonsense"})
	s.IsProblem(problem, errs.ErrActionTokenInvalid)

	// It's for nothing else.
	link := s.supportEmailLink(shop, owner, "help@example.com")
	problem = s.Nobody().PostVerifyEmail(models.VerifyEmailInput{Token: link.Token})
	s.IsProblem(problem, errs.ErrActionTokenInvalid)

	s.DB.TimePasses(s, 2*day)
	problem = s.Nobody().ConfirmSupportEmail(link)
	s.IsProblem(problem, errs.ErrActionTokenExpired)
}

// The address may be of somebody who never heard of the project.
func (s *Verification) TestAProjectSendsFewLinks() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.setSupportEmail(shop, owner, "help@example.com")
	for range 3 {
		problem := owner.SendSupportEmailConfirmation(shop.ID)
		s.NoProblem(problem)
	}

	problem := owner.SendSupportEmailConfirmation(shop.ID)
	s.IsProblem(problem, httpserver.ErrRateLimited)
}
