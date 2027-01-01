package profiles_test

import (
	"encoding/json"

	"IdentityX/gen/errs"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/authz"
)

func (s *Profiles) TestOnlyTheOwnerEditsAProfile() {
	ana := s.Seed.Person("ana")
	bia := s.Seed.Person("bia")

	body := models.UpsertProfileInput{Profile: json.RawMessage(`{}`)}
	_, problem := bia.UpsertPlatformProfile(ana.ID, body)
	s.IsProblem(problem, errs.ErrNotProfileOwner)
}

func (s *Profiles) TestProjectAdminsEditAUser() {
	owner := s.Seed.Person("owner")
	bia := s.Seed.Person("bia")
	shop := s.Seed.Project("shop", owner, bia)
	ana := s.Seed.User("ana", shop)
	body := models.UpsertProfileInput{Profile: json.RawMessage(`{}`)}

	_, problem := owner.UpsertProjectProfile(shop.ID, ana.ID, body)
	s.NoProblem(problem)

	// Bia is only a member.
	_, problem = bia.UpsertProjectProfile(shop.ID, ana.ID, body)
	s.IsProblem(problem, authz.ErrInsufficientRole)
}

func (s *Profiles) TestUserOfAnotherProjectIsNotFound() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	ana := s.Seed.User("ana", s.Seed.Project("bank", owner))

	_, problem := owner.GetProjectProfile(shop.ID, ana.ID)
	s.IsProblem(problem, errs.ErrProfileNotFound)

	body := models.UpsertProfileInput{Profile: json.RawMessage(`{}`)}
	_, problem = owner.UpsertProjectProfile(shop.ID, ana.ID, body)
	s.IsProblem(problem, errs.ErrActorNotFound)
}

// A user of a project isn't a person of the platform, even when public.
func (s *Profiles) TestUserIsNotAPersonOfThePlatform() {
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	ana := s.Seed.User("ana", shop)
	s.Seed.Profile(ana, models.ProfileVisibilityPublic)

	_, problem := s.Nobody().GetPlatformProfile(ana.ID)
	s.IsProblem(problem, errs.ErrProfileNotFound)
}

func (s *Profiles) TestProfileHasToFitTheSchema() {
	ana := s.Seed.Person("ana")

	body := models.UpsertProfileInput{Profile: json.RawMessage(`{"nickname": "Aninha"}`)}
	_, problem := ana.UpsertPlatformProfile(ana.ID, body)
	s.IsProblem(problem, errs.ErrProfileSchemaViolation)
	s.JSONEqual(problem.Extensions["errors"], `[{"field": "profile.nickname", "message": "the schema has no such field"}]`)
}
