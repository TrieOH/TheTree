package profiles_test

import (
	"encoding/json"

	"IdentityX/models"

	"github.com/TrieOH/ts/kit/authz"
)

// Reading a profile brings it to a schema with fewer fields, inside of objects
// and lists too. Nobody has to do anything.
func (s *Profiles) TestSchemaWithFewerFields() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	ana := s.Seed.User("ana", shop)

	schema := models.UpsertProfileSchemaInput{Active: true, Schema: json.RawMessage(`{
		"type": "object", "additionalProperties": false,
		"properties": {
			"name": {"type": "string"},
			"tagline": {"type": "string"},
			"hide": {"type": "object", "additionalProperties": false, "properties": {"name": {"type": "boolean"}, "tagline": {"type": "boolean"}}},
			"links": {"type": "array", "items": {"type": "object", "additionalProperties": false, "properties": {"url": {"type": "string"}, "label": {"type": "string"}}}}
		}
	}`)}
	_, problem := owner.UpsertProjectProfileSchema(shop.ID, schema)
	s.NoProblem(problem)

	body := models.UpsertProfileInput{Profile: json.RawMessage(`{
		"name": "Ana", "tagline": "Hi",
		"hide": {"name": true, "tagline": false},
		"links": [{"url": "https://ana.dev", "label": "Site"}]
	}`)}
	profile, problem := ana.UpsertProjectProfile(shop.ID, ana.ID, body)
	s.NoProblem(problem)
	s.Equal(profile.SchemaVersion, 1)

	schema.Schema = json.RawMessage(`{
		"type": "object", "additionalProperties": false,
		"properties": {
			"name": {"type": "string"},
			"hide": {"type": "object", "additionalProperties": false, "properties": {"name": {"type": "boolean"}}},
			"links": {"type": "array", "items": {"type": "object", "additionalProperties": false, "properties": {"url": {"type": "string"}}}}
		}
	}`)
	_, problem = owner.UpsertProjectProfileSchema(shop.ID, schema)
	s.NoProblem(problem)

	want := `{"name": "Ana", "hide": {"name": true}, "links": [{"url": "https://ana.dev"}]}`
	profile, problem = ana.GetProjectProfile(shop.ID, ana.ID)
	s.NoProblem(problem)
	s.JSONEqual(profile.Profile, want)
	s.Equal(profile.SchemaVersion, 2)
	s.Equal(profile.Outdated, false)

	// The database has it too.
	stored := s.DB.One[string](s, `SELECT profile::text FROM profiles WHERE actor_id = $1`, ana.ID)
	s.JSONEqual(json.RawMessage(stored), want)
}

// A profile without what a new schema requires waits for an admin of the project.
func (s *Profiles) TestSchemaWithOneMoreRequired() {
	owner := s.Seed.Person("owner")
	bia := s.Seed.Person("bia")
	shop := s.Seed.Project("shop", owner, bia)
	ana := s.Seed.User("ana", shop)
	leo := s.Seed.User("leo", shop)

	body := models.UpsertProfileInput{Profile: json.RawMessage(`{"name": "Ana"}`)}
	_, problem := ana.UpsertProjectProfile(shop.ID, ana.ID, body)
	s.NoProblem(problem)
	body = models.UpsertProfileInput{Profile: json.RawMessage(`{"name": "Leo", "city": "Rio"}`)}
	_, problem = leo.UpsertProjectProfile(shop.ID, leo.ID, body)
	s.NoProblem(problem)

	// The first schema is version 1, which they already have.
	schema := models.UpsertProfileSchemaInput{Schema: json.RawMessage(`{"type": "object"}`), Active: true}
	_, problem = owner.UpsertProjectProfileSchema(shop.ID, schema)
	s.NoProblem(problem)
	schema.Schema = json.RawMessage(`{"type": "object", "required": ["city"]}`)
	_, problem = owner.UpsertProjectProfileSchema(shop.ID, schema)
	s.NoProblem(problem)

	profile, problem := ana.GetProjectProfile(shop.ID, ana.ID)
	s.NoProblem(problem)
	s.Equal(profile.Outdated, true)
	profile, problem = leo.GetProjectProfile(shop.ID, leo.ID)
	s.NoProblem(problem)
	s.Equal(profile.Outdated, false)

	outdated, problem := owner.ListOutdatedProjectProfiles(shop.ID)
	s.NoProblem(problem)
	s.Equal(len(outdated), 1)
	s.Equal(outdated[0].ActorID, ana.ID)

	_, problem = bia.ListOutdatedProjectProfiles(shop.ID)
	s.IsProblem(problem, authz.ErrInsufficientRole)
}

func (s *Profiles) TestOnlyAdminsListThePlatformsOutdatedProfiles() {
	ana := s.Seed.Person("ana")
	support := s.Seed.Support("support")

	_, problem := ana.ListOutdatedPlatformProfiles()
	s.IsProblem(problem, authz.ErrInsufficientRole)

	_, problem = support.ListOutdatedPlatformProfiles()
	s.IsProblem(problem, authz.ErrInsufficientRole)
}

// The platform's schema is in the binary. A deploy puts it back in the
// database, and brings the profiles saved with another one up to it.
func (s *Profiles) TestDeployUpdatesProfiles() {
	admin := s.Seed.SuperAdmin("admin")
	ana := s.Seed.Person("ana")
	bia := s.Seed.Person("bia")

	schema := models.UpsertProfileSchemaInput{Schema: json.RawMessage(`{"type": "object"}`), Active: true}
	_, problem := admin.UpsertPlatformProfileSchema(schema)
	s.NoProblem(problem)

	body := models.UpsertProfileInput{Profile: json.RawMessage(`{"bio": "hello", "nickname": "Aninha"}`)}
	_, problem = ana.UpsertPlatformProfile(ana.ID, body)
	s.NoProblem(problem)

	body = models.UpsertProfileInput{Profile: json.RawMessage(`{"bio": 5}`)}
	_, problem = bia.UpsertPlatformProfile(bia.ID, body)
	s.NoProblem(problem)

	s.Deploy()

	// The schema has no nickname, so it's gone. Ana still asks the app from
	// before the deploy, which keeps the old schema for a minute: if the deploy
	// did nothing, reading wouldn't fix her profile and hide it.
	profile, problem := ana.GetPlatformProfile(ana.ID)
	s.NoProblem(problem)
	s.JSONEqual(profile.Profile, `{"bio": "hello"}`)

	// Removing fields can't fix bia's, so it waits for an admin.
	outdated, problem := admin.ListOutdatedPlatformProfiles()
	s.NoProblem(problem)
	s.Equal(len(outdated), 1)
	s.Equal(outdated[0].ActorID, bia.ID)
}

// Organizations have a schema of their own. No request changes it, so SQL does.
func (s *Profiles) TestDeployUpdatesOrganizations() {
	ana := s.Seed.Person("ana")
	fits := s.Seed.Org("fits", ana)
	broken := s.Seed.Org("broken", ana)
	s.DB.Exec(s, `UPDATE project_profile_schemas SET schema = '{"type": "object"}' WHERE scope = 'organization'`)

	body := models.UpsertOrganizationProfileInput{Profile: json.RawMessage(`{"description": "hello", "motto": "hi"}`)}
	_, problem := ana.UpsertOrganizationProfile(fits.ID, body)
	s.NoProblem(problem)

	body = models.UpsertOrganizationProfileInput{Profile: json.RawMessage(`{"description": 5}`)}
	_, problem = ana.UpsertOrganizationProfile(broken.ID, body)
	s.NoProblem(problem)

	s.Deploy()

	// As above, ana asks the app from before the deploy.
	profile, problem := ana.GetProfileByHandle("fits")
	s.NoProblem(problem)
	s.JSONEqual(profile.Profile, `{"description": "hello"}`)
	s.Equal(profile.Outdated, false)

	profile, problem = ana.GetProfileByHandle("broken")
	s.NoProblem(problem)
	s.Equal(profile.Outdated, true)
}
