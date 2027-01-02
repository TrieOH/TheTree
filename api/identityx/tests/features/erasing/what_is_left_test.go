package erasing_test

import (
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"
)

// Where the database still has the ID of what was erased. Each test leaves out
// the tables that keep it, and says why.

func (s *Erasing) TestADeletedProjectAndOrganization() {
	staff, owner, colleague := s.Seed.Admin("staff"), s.Seed.Person("owner"), s.Seed.Person("colleague")
	guest := s.Seed.Person("guest")
	org := s.Seed.Org("acme", owner)
	shop := s.Seed.OrgProject("shop", owner, org)
	s.Seed.ProjectAdmin(shop, colleague)
	user := s.Seed.User("user", shop)
	s.publishTerms(shop, owner, user)
	s.workOn(shop, colleague, user)
	s.moderate(shop, staff)
	invitation := models.CreateOrganizationInvitationInput{Email: "guest@example.com", Role: models.InvitationRoleMember}
	_, problem := owner.CreateOrganizationInvitation(org.ID, invitation)
	s.NoProblem(problem)
	// Somebody else's project, which loses nothing.
	blog := s.Seed.Project("blog", s.Seed.Person("bystander"))
	reader := s.Seed.User("reader", blog)
	ofBlog, ofReader := s.DB.StillNames(s, blog.ID), s.DB.StillNames(s, reader.ID)

	problem = owner.DeleteProject(shop.ID)
	s.NoProblem(problem)
	problem = owner.DeleteOrganization(org.ID)
	s.NoProblem(problem)
	s.DB.TimePasses(s, 30*day)
	s.erase()

	nowhere := map[string]int{}
	s.Equal(s.DB.StillNames(
		s, shop.ID,
		"audit_log",       // 6 months, or 5 years
		"project_reports", // 2 years
		"legal_documents", // what people accepted
		"notifications",   // its owner's own
	), nowhere)
	s.Equal(s.DB.StillNames(s, org.ID, "audit_log"), nowhere)
	s.Equal(s.DB.StillNames(
		s, user.ID,
		"audit_log",
		"legal_acceptances", // 10 years
	), nowhere)
	s.Equal(s.DB.Count(s, `legal_notices`), 0) // the emails about its terms
	s.hearsNothing(guest)
	s.Equal(s.DB.StillNames(s, blog.ID), ofBlog)
	s.Equal(s.DB.StillNames(s, reader.ID), ofReader)
}

// What somebody did in a project that isn't theirs stays, with only their ID.
func (s *Erasing) TestAClosedAccount() {
	staff, owner, colleague := s.Seed.Admin("staff"), s.Seed.Person("owner"), s.Seed.Person("colleague")
	guest := s.Seed.Person("guest")
	shop := s.Seed.Project("shop", owner)
	s.Seed.ProjectAdmin(shop, colleague)
	user := s.Seed.User("user", shop)
	s.publishTerms(shop, owner, user)
	s.workOn(shop, colleague, user)
	s.moderate(shop, staff)

	s.leave(colleague)
	s.leave(staff)
	s.DB.TimePasses(s, 30*day)
	s.erase()
	s.RunJob("cleanup_blacklist") // their last session ended long ago

	nowhere := map[string]int{}
	s.Equal(s.DB.StillNames(
		s, colleague.ID,
		"audit_log",
		"bans",                  // who banned somebody
		"legal_document_drafts", // who scheduled it
		"notifications",         // the owner hears that their API keys still work
	), nowhere)
	s.Equal(s.DB.StillNames(
		s, staff.ID,
		"audit_log",
		"bans",
		"project_reports",  // who handled it
		"project_warnings", // who gave it
	), nowhere)
	s.hearsNothing(guest)
	s.Equal(s.DB.Count(s, `projects WHERE id = $1`, shop.ID), 1)
	s.Equal(s.DB.Count(s, `actors WHERE id = $1`, user.ID), 1)
}

// hearsNothing checks that somebody has no notifications: one of an invitation
// repeats it, and goes with it.
func (s *Erasing) hearsNothing(who *identityxtest.Person) {
	s.Helper()
	told, problem := who.ListMyNotifications()
	s.NoProblem(problem)
	s.Equal(len(told.Items), 0)
}
