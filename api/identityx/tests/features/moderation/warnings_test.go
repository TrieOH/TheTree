package moderation_test

import (
	"time"
	"uuid"

	"IdentityX/gen/client"
	"IdentityX/gen/errs"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/authz"
)

func (s *Moderation) TestWarningAProject() {
	admin, owner, stranger := s.Seed.Admin("admin"), s.Seed.Person("owner"), s.Seed.Person("stranger")
	shop := s.Seed.Project("shop", owner)
	user := s.Seed.User("user", shop)
	warning := client.WarnProjectRequest{Reason: "No terms."}
	_, problem := owner.WarnProject(shop.ID, warning)
	s.IsProblem(problem, authz.ErrInsufficientRole)

	given, problem := admin.WarnProject(shop.ID, warning)
	s.NoProblem(problem)
	s.Equal(given.Deadline, (*time.Time)(nil))
	s.emailed(owner, "A warning about your project shop", "No terms.", "contact@idx.test")
	kind := new(models.NotificationProjectWarned)
	told, problem := owner.ListMyNotifications(client.ListMyNotificationsParams{Kind: kind})
	s.NoProblem(problem)
	s.Equal(len(told.Items), 1)

	// The project doesn't learn who gave it.
	warnings, problem := owner.ListProjectWarnings(shop.ID)
	s.NoProblem(problem)
	s.Equal(len(warnings), 1)
	s.Equal(warnings[0].WarnedBy, (*uuid.UUID)(nil))
	warnings, problem = admin.ListProjectWarnings(shop.ID)
	s.NoProblem(problem)
	s.Equal(warnings[0].WarnedBy, &admin.ID)
	_, problem = stranger.ListProjectWarnings(shop.ID)
	s.IsProblem(problem, authz.ErrInsufficientRole)

	// A warning closes nothing.
	_, problem = user.LogIn()
	s.NoProblem(problem)
}

func (s *Moderation) TestAWarningWithADeadline() {
	admin, owner := s.Seed.Admin("admin"), s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	passed := client.WarnProjectRequest{Reason: "No terms.", Deadline: new(time.Now().Add(-time.Minute))}
	_, problem := admin.WarnProject(shop.ID, passed)
	s.IsProblem(problem, errs.ErrWarningDeadlinePassed)

	at := time.Now().Add(2 * day).Truncate(time.Second)
	_, problem = admin.WarnProject(shop.ID, client.WarnProjectRequest{Reason: "No terms.", Deadline: &at})
	s.NoProblem(problem)
	s.emailed(owner, "A warning about your project shop", at.In(models.Brasilia).Format("2006-01-02 15:04"))
	warnings, problem := owner.ListProjectWarnings(shop.ID)
	s.NoProblem(problem)
	s.Equal(warnings[0].Deadline.Equal(at), true)
}
