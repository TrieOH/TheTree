package verification_test

import (
	"strings"
	"time"

	"IdentityX/gen/client"
	"IdentityX/gen/errs"
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"
)

// During a grace, a project that isn't verified goes on without the limit.

func (s *Verification) TestLosingARequirementStartsAGrace() {
	owner := s.Seed.Person("owner")
	shop := s.verifiedProject(owner)
	s.Seed.Users(shop, 60)

	problem := owner.RemoveDataProtectionContact(shop.ID)
	s.NoProblem(problem)
	s.Jobs.Work(s)
	email := s.Mail.One(s)
	s.Equal(email.IsTo("owner@example.com"), true)
	s.Equal(email.Subject, "Your project shop isn't verified any more")
	s.Equal(email.Contains(models.RequiresDataProtectionContact.Name()), true)
	s.Equal(s.told(owner, models.NotificationVerificationLost), 1)

	checklist, problem := owner.GetProjectVerification(shop.ID)
	s.NoProblem(problem)
	s.Equal(checklist.Verified, false)
	s.Equal(checklist.Grace != nil, true)
	s.Equal(checklist.Grace.Reason, models.GraceRequirementLost)
	s.Equal(time.Until(checklist.Grace.EndsAt).Round(time.Hour), 30*day)
	s.Equal(checklist.SignUpsOpen, true)
	register := models.IDXRegisterInput{Email: "ana@example.com", Password: identityxtest.Password}
	problem = s.Nobody().PostRegister(register, client.PostRegisterParams{ProjectID: &shop.ID})
	s.NoProblem(problem)

	// It's only for the limit.
	page, problem := s.Nobody().GetListedProject(shop.ID)
	s.NoProblem(problem)
	s.Equal(page.Verified, false)

	// Losing more changes nothing about it.
	problem = owner.RemoveProjectDomain(shop.ID)
	s.NoProblem(problem)
	s.RunJob("verifications.check")
	s.Jobs.Work(s)
	s.Equal(len(s.Mail.To(s, "owner@example.com")), 1)
}

func (s *Verification) TestTheAuditLogHasEachChange() {
	owner := s.Seed.Person("owner")
	shop := s.verifiedProject(owner)
	problem := owner.RemoveDataProtectionContact(shop.ID)
	s.NoProblem(problem)

	verified, problem := owner.ListProjectAuditLog(shop.ID, client.ListProjectAuditLogParams{Action: new(models.AuditProjectVerified)})
	s.NoProblem(problem)
	s.Equal(len(verified.Items), 1)
	s.Equal(verified.Items[0].ActorKind, models.AuditActorSystem)

	lost, problem := owner.ListProjectAuditLog(shop.ID, client.ListProjectAuditLogParams{Action: new(models.AuditProjectVerificationLost)})
	s.NoProblem(problem)
	s.Equal(len(lost.Items), 1)
	s.Equal(lost.Items[0].ActorKind, models.AuditActorSystem)
	s.Equal(strings.Contains(string(*lost.Items[0].After), `"missing":"data_protection_contact"`), true)
}

func (s *Verification) TestTheEndOfAGrace() {
	owner := s.Seed.Person("owner")
	shop := s.verifiedProject(owner)
	s.Seed.Users(shop, 60)
	problem := owner.RemoveDataProtectionContact(shop.ID)
	s.NoProblem(problem)
	s.Jobs.Work(s)
	s.Mail.Clean(s)

	s.DB.TimePasses(s, 24*day)
	s.RunJob("verifications.check")
	s.Jobs.Work(s)
	s.Mail.Empty(s)

	// 5 days before, and once.
	s.DB.TimePasses(s, 2*day)
	s.RunJob("verifications.check")
	s.RunJob("verifications.check")
	s.Jobs.Work(s)
	s.Equal(s.Mail.One(s).Subject, "Your project shop will soon be limited")
	s.Equal(s.told(owner, models.NotificationVerificationGraceEnding), 1)
	s.Mail.Clean(s)

	s.DB.TimePasses(s, 5*day)
	s.RunJob("verifications.check")
	s.RunJob("verifications.check")
	s.Jobs.Work(s)
	s.Equal(s.Mail.One(s).Subject, "Your project shop takes no new accounts")
	s.Equal(s.told(owner, models.NotificationUserLimit), 1)

	register := models.IDXRegisterInput{Email: "ana@example.com", Password: identityxtest.Password}
	problem = s.Nobody().PostRegister(register, client.PostRegisterParams{ProjectID: &shop.ID})
	s.IsProblem(problem, errs.ErrSignUpsClosed)
	checklist, problem := owner.GetProjectVerification(shop.ID)
	s.NoProblem(problem)
	s.Equal(checklist.Grace == nil, true)
	s.Equal(checklist.SignUpsOpen, false)
	s.Equal(checklist.Users, 60)
}

// The projects from before the limit got 60 days, and their owners hear of it
// at the first check.
func (s *Verification) TestAProjectFromBeforeTheLimit() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.BeforeTheUserLimit(shop)
	s.Seed.Users(shop, 60)

	s.RunJob("verifications.check")
	s.RunJob("verifications.check")
	s.Jobs.Work(s)
	s.Equal(s.Mail.One(s).Subject, "Verify your project shop")
	s.Equal(s.told(owner, models.NotificationVerificationGrace), 1)

	register := models.IDXRegisterInput{Email: "ana@example.com", Password: identityxtest.Password}
	problem := s.Nobody().PostRegister(register, client.PostRegisterParams{ProjectID: &shop.ID})
	s.NoProblem(problem)
	checklist, problem := owner.GetProjectVerification(shop.ID)
	s.NoProblem(problem)
	s.Equal(checklist.Grace != nil, true)
	s.Equal(checklist.Grace.Reason, models.GraceExistingProject)
	s.Equal(checklist.SignUpsOpen, true)
}

// Another owner starts without the last one's identity and agreement.
func (s *Verification) TestATransferLosesTheVerification() {
	owner, bia := s.Seed.Person("owner"), s.Seed.Person("bia")
	shop := s.verifiedProject(owner)

	_, problem := owner.TransferProject(shop.ID, models.TransferProjectInput{TargetActorID: &bia.ID})
	s.NoProblem(problem)
	s.Equal(s.missing(shop, bia), []models.ProjectRequirement{models.RequiresLegalIdentity, models.RequiresAgreement})
	s.Jobs.Work(s)
	email := s.Mail.One(s)
	s.Equal(email.IsTo("bia@example.com"), true)
	s.Equal(email.Subject, "Your project shop isn't verified any more")
}
