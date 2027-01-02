package moderation_test

import (
	"IdentityX/gen/client"
	"IdentityX/gen/errs"
	"IdentityX/models"
)

// What somebody banned from the platform owns.

// Their personal projects close, and their organizations' don't.
func (s *Moderation) TestTheProjectsOfABannedOwner() {
	admin, owner, colleague := s.Seed.Admin("admin"), s.Seed.Person("owner"), s.Seed.Person("colleague")
	org := s.Seed.Org("acme", owner)
	s.Seed.OrgAdmin(org, colleague)
	personal, inOrg := s.Seed.Project("personal", owner), s.Seed.OrgProject("inorg", owner, org)
	ana, leo := s.Seed.User("ana", personal), s.Seed.User("leo", inOrg)
	personalServer, orgServer := s.Seed.Server(personal, owner), s.Seed.Server(inOrg, owner)

	_, problem := admin.BanPlatformUser(owner.ID, why)
	s.NoProblem(problem)
	s.emailed(owner, "Your IdentityX account was banned", why.Reason, "Your personal projects are closed too")
	_, problem = owner.ListProjects()
	s.IsProblem(problem, errs.ErrTokenRevoked)
	_, problem = ana.LogIn()
	s.IsProblem(problem, &errs.ProjectBannedError{})
	_, problem = leo.LogIn()
	s.NoProblem(problem)
	_, problem = personalServer.GetIntrospect()
	s.IsProblem(problem, errs.ErrInvalidAPIKey)
	_, problem = orgServer.GetIntrospect()
	s.NoProblem(problem)
	s.Equal(s.listed(), []string{"inorg"})

	problem = admin.UnbanPlatformUser(owner.ID)
	s.NoProblem(problem)
	_, problem = ana.LogIn()
	s.NoProblem(problem)
}

// An offer only waits for an answer where the agreement is required.

// The ban takes back the projects of their own. Their colleague can still take
// the organization over.
func (s *LegalRequired) TestWhatABannedOwnerOffers() {
	admin, owner, ana := s.Seed.Admin("admin"), s.Seed.Person("owner"), s.Seed.Person("ana")
	shop, org := s.Seed.Project("shop", owner), s.Seed.Org("acme", owner)
	s.Seed.OrgAdmin(org, ana)
	s.Seed.OrgProject("blog", owner, org) // without one, there's nothing to accept
	_, problem := owner.TransferProject(shop.ID, models.TransferProjectInput{TargetActorID: &ana.ID})
	s.NoProblem(problem)
	_, problem = owner.TransferOrganizationOwnership(org.ID, models.TransferOrganizationOwnershipInput{NewOwnerID: ana.ID})
	s.NoProblem(problem)
	waiting, problem := ana.ListMyTransfers()
	s.NoProblem(problem)
	s.Equal(len(waiting), 2)

	_, problem = admin.BanPlatformUser(owner.ID, why)
	s.NoProblem(problem)
	waiting, problem = ana.ListMyTransfers()
	s.NoProblem(problem)
	s.Equal(len(waiting), 1)
	s.Equal(waiting[0].OrganizationID, &org.ID)
	_, problem = ana.AcceptTransfer(waiting[0].ID, client.AcceptTransferRequest{AgreementVersion: new("1.0")})
	s.NoProblem(problem)
}

func (s *LegalRequired) TestWhatSomebodyBannedWasOffered() {
	admin, owner, ana := s.Seed.Admin("admin"), s.Seed.Person("owner"), s.Seed.Person("ana")
	shop := s.Seed.Project("shop", owner)
	_, problem := owner.TransferProject(shop.ID, models.TransferProjectInput{TargetActorID: &ana.ID})
	s.NoProblem(problem)
	_, problem = owner.GetProjectTransfer(shop.ID)
	s.NoProblem(problem)

	_, problem = admin.BanPlatformUser(ana.ID, why)
	s.NoProblem(problem)
	_, problem = owner.GetProjectTransfer(shop.ID)
	s.IsProblem(problem, errs.ErrTransferNotFound)
}

func (s *Moderation) TestTheInvitationsOfABannedOwner() {
	admin, owner, ana := s.Seed.Admin("admin"), s.Seed.Person("owner"), s.Seed.Person("ana")
	shop, theirs := s.Seed.Project("shop", owner), s.Seed.Project("theirs", ana)
	toAna := models.CreateProjectInvitationInput{Email: "ana@example.com", Role: models.InvitationRoleAdmin}
	sent, problem := owner.CreateProjectInvitation(shop.ID, toAna)
	s.NoProblem(problem)
	toOwner := models.CreateProjectInvitationInput{Email: "owner@example.com", Role: models.InvitationRoleAdmin}
	_, problem = ana.CreateProjectInvitation(theirs.ID, toOwner)
	s.NoProblem(problem)

	_, problem = admin.BanPlatformUser(owner.ID, why)
	s.NoProblem(problem)
	_, problem = ana.AcceptInvitation(sent.ID)
	s.IsProblem(problem, errs.ErrInvitationNotPending)
	// What they got stays, or its project would learn of the ban from it.
	invitations, problem := ana.ListProjectInvitations(theirs.ID)
	s.NoProblem(problem)
	s.Equal(len(invitations), 1)
	s.Equal(invitations[0].Status, models.InvitationStatusPending)
}

// Nobody can give them anything more to own, and the answer doesn't say why.
func (s *Moderation) TestGivingToABannedOwner() {
	admin, owner, ana := s.Seed.Admin("admin"), s.Seed.Person("owner"), s.Seed.Person("ana")
	org := s.Seed.Org("acme", owner)
	s.Seed.OrgAdmin(org, ana)
	theirs := s.Seed.Project("theirs", ana)
	_, problem := admin.BanPlatformUser(owner.ID, why)
	s.NoProblem(problem)

	_, problem = ana.TransferProject(theirs.ID, models.TransferProjectInput{TargetActorID: &owner.ID})
	s.IsProblem(problem, errs.ErrOwnerUnavailable)
	_, problem = ana.TransferProject(theirs.ID, models.TransferProjectInput{TargetOrganizationID: &org.ID})
	s.IsProblem(problem, errs.ErrOwnerUnavailable)
	another := models.CreateProjectInput{Name: "another", BrandSlug: "another", OrganizationID: &org.ID}
	_, problem = ana.CreateProject(another)
	s.IsProblem(problem, errs.ErrOwnerUnavailable)
}

// Somebody banned can't accept the agreement, so their being late doesn't
// close the projects that the ban leaves open.
func (s *LegalRequired) TestABannedOwnerIsntLate() {
	admin, owner := s.Seed.Admin("admin"), s.Seed.Person("owner")
	shop := s.Seed.OrgProject("shop", owner, s.Seed.Org("acme", owner))
	user := s.Seed.User("user", shop)
	s.Seed.Agreement("2.0")
	s.DB.TimePasses(s, 31*day)
	_, problem := user.LogIn()
	s.IsProblem(problem, &errs.ProjectAgreementOverdueError{})

	_, problem = admin.BanPlatformUser(owner.ID, why)
	s.NoProblem(problem)
	_, problem = user.LogIn()
	s.NoProblem(problem)
}
