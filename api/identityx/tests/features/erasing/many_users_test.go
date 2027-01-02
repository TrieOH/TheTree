package erasing_test

import "github.com/TrieOH/ts/kit/testclient"

// users is one more than a transaction deletes.
const users = 201

func (s *Erasing) TestAProjectWithManyUsers() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.Users(shop, users)
	problem := owner.DeleteProject(shop.ID)
	s.NoProblem(problem)
	s.DB.TimePasses(s, 30*day)

	s.RunJob("erase_deleted")
	s.Equal(s.DB.Count(s, `projects`), 0)
	s.Equal(s.DB.Count(s, `actors`), 1) // the owner
}

// Both jobs run at the same minute, and a queue can deliver each more than once.
func (s *Erasing) TestErasingAtOnce() {
	owner := s.Seed.Person("owner")
	deleted, paused := s.Seed.Project("deleted", owner), s.Seed.Project("paused", owner)
	s.Seed.Users(deleted, users)
	s.Seed.Users(paused, users)
	problem := owner.DeleteProject(deleted.ID)
	s.NoProblem(problem)
	s.leave(owner, "paused")
	s.DB.TimePasses(s, 30*day)

	s.AtOnce(4, func(int) *testclient.Problem {
		s.RunJob("erase_deleted")
		return nil
	}, func(int) *testclient.Problem {
		s.RunJob("purge_deactivated_actors")
		return nil
	})
	s.erase() // a run skips what another one holds

	s.Equal(s.DB.Count(s, `actors`), 0)
	s.Equal(s.DB.Count(s, `projects`), 0)
	// Each of them once.
	s.Equal(s.DB.Count(s, `audit_log WHERE action = 'project.erased'`), 2)
	s.Equal(s.DB.Count(s, `audit_log WHERE action = 'user.deleted'`), 2*users+1)
}
