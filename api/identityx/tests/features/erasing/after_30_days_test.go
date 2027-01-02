package erasing_test

import (
	"slices"
	"time"

	"IdentityX/gen/cachetags"
	"IdentityX/gen/client"
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/jobs/jobstest"
)

func (s *Erasing) TestADeletedProjectStaysFor30Days() {
	owner := s.Seed.Person("owner")
	org := s.Seed.Org("acme", owner)
	shop := s.Seed.OrgProject("shop", owner, org)
	s.Seed.User("user", shop)
	problem := owner.DeleteProject(shop.ID)
	s.NoProblem(problem)
	problem = owner.DeleteOrganization(org.ID)
	s.NoProblem(problem)

	s.DB.TimePasses(s, 30*day-time.Minute)
	s.erase()
	s.Equal(s.DB.Count(s, `projects`), 1)
	s.Equal(s.DB.Count(s, `organizations`), 1)
	s.Equal(s.DB.Count(s, `actors`), 2)

	s.DB.TimePasses(s, time.Minute)
	s.erase()
	s.Equal(s.DB.Count(s, `projects`), 0)
	s.Equal(s.DB.Count(s, `organizations`), 0)
	s.Equal(s.DB.Count(s, `actors`), 1) // the owner
}

// It takes their own projects, and the users of those.
func (s *Erasing) TestAClosedAccountStaysFor30Days() {
	owner, other := s.Seed.Person("owner"), s.Seed.Person("other")
	s.Seed.User("user", s.Seed.Project("shop", owner))
	s.Seed.User("reader", s.Seed.Project("blog", other, owner))
	s.leave(owner, "shop")

	s.DB.TimePasses(s, 30*day-time.Minute)
	s.erase()
	s.Equal(s.DB.Count(s, `projects`), 2)
	s.Equal(s.DB.Count(s, `actors`), 4)

	s.DB.TimePasses(s, time.Minute)
	s.RunJob("erase_deleted") // the project only goes with its owner
	s.Equal(s.DB.Count(s, `projects`), 2)
	s.erase()
	s.Equal(s.DB.All[string](s, `SELECT name FROM projects`), []string{"blog"})
	s.Equal(s.DB.All[string](s, `SELECT email::text FROM actors ORDER BY email`), []string{"other@example.com", "reader@example.com"})
}

func (s *Erasing) TestTheAuditLogHasWhatWasErased() {
	staff, owner := s.Seed.Admin("staff"), s.Seed.Person("owner")
	org := s.Seed.Org("acme", owner)
	shop := s.Seed.OrgProject("shop", owner, org)
	user := s.Seed.User("user", shop)
	problem := owner.DeleteProject(shop.ID)
	s.NoProblem(problem)
	problem = owner.DeleteOrganization(org.ID)
	s.NoProblem(problem)
	s.DB.TimePasses(s, 30*day)
	s.erase()

	erased := s.logged(staff, models.AuditProjectErased)
	s.Equal(erased.TargetID, &shop.ID)
	s.Equal(erased.OrganizationID, &org.ID)
	erased = s.logged(staff, models.AuditOrganizationErased)
	s.Equal(erased.TargetID, &org.ID)
	erased = s.logged(staff, models.AuditUserDeleted)
	s.Equal(erased.TargetID, &user.ID)
	s.Equal(erased.ProjectID, &shop.ID)

	// There's nothing left to erase, or to log.
	entries := s.DB.Count(s, `audit_log`)
	s.erase()
	s.Equal(s.DB.Count(s, `audit_log`), entries)
}

func (s *Erasing) TestTheEdgeForgetsAnErasedProject() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	problem := owner.DeleteProject(shop.ID)
	s.NoProblem(problem)
	s.DB.TimePasses(s, 30*day)
	s.Jobs.Take()

	s.erase()
	purges := jobstest.Args[httpcache.PurgeMessage](s, s.Jobs.Take(), httpcache.PurgeKind)
	s.Equal(len(purges), 1)
	s.Equal(slices.Contains(purges[0].Tags, cachetags.Profiles(shop.ID)), true)
}

// logged is the only entry of an action, which nobody did.
func (s *Erasing) logged(staff *identityxtest.Person, action models.AuditAction) models.AuditEntry {
	s.Helper()
	log, problem := staff.ListPlatformAuditLog(client.ListPlatformAuditLogParams{Action: &action, IncludeRoutine: new(true)})
	s.NoProblem(problem)
	s.Equal(len(log.Items), 1)
	s.Equal(log.Items[0].ActorKind, models.AuditActorSystem)
	return log.Items[0]
}
