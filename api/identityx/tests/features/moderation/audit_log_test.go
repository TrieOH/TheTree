package moderation_test

import (
	"uuid"

	"IdentityX/gen/client"
	"IdentityX/models"
)

// The platform's log has the admin. The project's only has what happened.
func (s *Moderation) TestTheAuditLogOfABan() {
	admin, owner := s.Seed.Admin("admin"), s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	_, problem := admin.BanProject(shop.ID, why)
	s.NoProblem(problem)
	action := new(models.AuditProjectBanned)

	log, problem := owner.ListProjectAuditLog(shop.ID, client.ListProjectAuditLogParams{Action: action})
	s.NoProblem(problem)
	s.Equal(len(log.Items), 1)
	s.Equal(log.Items[0].ActorKind, models.AuditActorSystem)
	s.Equal(log.Items[0].ActorID, (*uuid.UUID)(nil))
	s.Equal(log.Items[0].IP, (*string)(nil))
	s.Equal(log.Items[0].UserAgent, (*string)(nil))
	// Nor does asking for the admin find them.
	log, problem = owner.ListProjectAuditLog(shop.ID, client.ListProjectAuditLogParams{ActorID: &admin.ID})
	s.NoProblem(problem)
	s.Equal(len(log.Items), 0)

	log, problem = admin.ListPlatformAuditLog(client.ListPlatformAuditLogParams{Action: action})
	s.NoProblem(problem)
	s.Equal(len(log.Items), 1)
	s.Equal(log.Items[0].ActorID, &admin.ID)
	// The reason is free text about a person, so the log doesn't have it.
	s.Equal(s.DB.Count(s, `audit_log a WHERE a::text LIKE '%' || $1 || '%'`, why.Reason), 0)
}

func (s *Moderation) TestARefusedSignInIsInTheLog() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	user := s.Seed.User("user", shop)
	_, problem := owner.BanProjectUser(shop.ID, user.ID, why)
	s.NoProblem(problem)
	_, problem = user.LogIn()
	s.IsProblem(problem, banned)

	action := new(models.AuditUserLogin)
	log, problem := owner.ListProjectAuditLog(shop.ID, client.ListProjectAuditLogParams{Action: action, TargetID: &user.ID})
	s.NoProblem(problem)
	s.Equal(log.Items[0].Outcome, models.AuditFailure)
	s.JSONEqual(*log.Items[0].After, `{"method": "password", "reason": "banned"}`)
}
