package profiles_test

import (
	"encoding/json"

	"IdentityX/models"
)

func (s *Profiles) TestPublicProfileIsCached() {
	ana := s.ClientAs("ana@example.com")
	body := models.UpsertProfileInput{
		Handle:     new(models.Handle("ana")),
		Visibility: new(models.ProfileVisibilityPublic),
		Profile:    json.RawMessage(`{}`),
	}
	_, problem := ana.UpsertPlatformProfile(ana.ID, body)
	s.NoProblem(problem)

	anyone := s.Nobody()
	_, problem = anyone.GetPlatformProfile(ana.ID)
	s.NoProblem(problem)
	s.IsCached(anyone.LastResponse())

	_, problem = anyone.GetProfileByHandle("ana")
	s.NoProblem(problem)
	s.IsCached(anyone.LastResponse())
}

// Only some people may read it, and the edge doesn't know who is asking.
func (s *Profiles) TestPrivateProfileIsNotCached() {
	ana := s.ClientAs("ana@example.com")
	body := models.UpsertProfileInput{
		Handle:     new(models.Handle("ana")),
		Visibility: new(models.ProfileVisibilityPrivate),
		Profile:    json.RawMessage(`{}`),
	}
	_, problem := ana.UpsertPlatformProfile(ana.ID, body)
	s.NoProblem(problem)

	_, problem = ana.GetPlatformProfile(ana.ID)
	s.NoProblem(problem)
	s.NotCached(ana.LastResponse())

	_, problem = ana.GetProfileByHandle("ana")
	s.NoProblem(problem)
	s.NotCached(ana.LastResponse())
}

func (s *Profiles) TestHidingAProfilePurgesItsPages() {
	ana := s.ClientAs("ana@example.com")
	body := models.UpsertProfileInput{
		Handle:     new(models.Handle("ana")),
		Visibility: new(models.ProfileVisibilityPublic),
		Profile:    json.RawMessage(`{}`),
	}
	_, problem := ana.UpsertPlatformProfile(ana.ID, body)
	s.NoProblem(problem)

	anyone := s.Nobody()
	_, problem = anyone.GetPlatformProfile(ana.ID)
	s.NoProblem(problem)
	byIDRes := anyone.LastResponse()

	_, problem = anyone.GetProfileByHandle("ana")
	s.NoProblem(problem)
	byHandleRes := anyone.LastResponse()

	body.Visibility = new(models.ProfileVisibilityPrivate)
	_, problem = ana.UpsertPlatformProfile(ana.ID, body)
	s.NoProblem(problem)
	updateRes := ana.LastResponse()

	s.IsPurgedBy(byIDRes, updateRes)
	s.IsPurgedBy(byHandleRes, updateRes)
}
