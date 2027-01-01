package profiles_test

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"testing"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
)

// incident is a file of the time a project's new schema had fewer fields than
// the last one, as they were reported.
func incident(t *testing.T, name string) json.RawMessage {
	t.Helper()
	b, err := fs.ReadFile(os.DirFS("testdata"), name)
	api.Must(t, "read "+name, err)
	return b
}

func fields(t *testing.T, doc json.RawMessage) map[string]any {
	t.Helper()
	var out map[string]any
	api.Must(t, "decode the profile", json.Unmarshal(doc, &out))
	return out
}

// Reading a profile brings it to a schema with fewer fields: what the schema no
// longer has is gone, and nobody has to do anything.
func TestASchemaWithFewerFields(t *testing.T) {
	f := api.New(t)
	owner, ana := f.AppOwner(), f.User(f.App.ID, "ana@example.com")
	path := projectProfile(f.App, ana)
	schema := func(name string) {
		t.Helper()
		owner.Call(http.MethodPut, f.Path("/profile-schema"), api.Object{"schema": incident(t, name), "active": true}).Is(http.StatusOK)
	}
	schema("schema_v1_full.json")
	saved := save(ana, path, api.Object{"profile": incident(t, "fully_filled_v1_profile.json")}).Read[models.ActorProfile](http.StatusOK)
	if saved.SchemaVersion != 1 {
		t.Fatalf("saved with the schema's version %d, want 1", saved.SchemaVersion)
	}
	schema("schema_v2_new.json")

	got := new(ana.Call(http.MethodGet, path, nil).Read[models.ActorProfile](http.StatusOK))
	stored, err := f.DB.GetActorProfile(t.Context(), &ana.ID)
	api.Must(t, "read the stored one", err)
	for where, p := range map[string]*models.ActorProfile{"the answer": got, "the database": stored} {
		doc := fields(t, p.Profile)
		visibility, _ := doc["visibility"].(map[string]any)
		if p.SchemaVersion != 2 || p.Outdated || doc["legalName"] != "Jane Doe" || visibility["hideLegalName"] != true {
			t.Errorf("%s has %+v: %s", where, p, p.Profile)
		}
		for _, gone := range []string{"tagline", "location"} {
			if _, there := doc[gone]; there {
				t.Errorf("%s still has %s", where, gone)
			}
		}
		if _, there := visibility["hideSocials"]; there {
			t.Errorf("%s still has hideSocials", where)
		}
	}
}

// A profile without what a new schema requires is outdated. Each place's admins
// see their own, because the private ones are in the list too.
func TestListingOutdatedProfiles(t *testing.T) {
	f := api.New(t)
	owner, ana := f.AppOwner(), f.User(f.App.ID, "ana@example.com")
	fine := f.User(f.App.ID, "fine@example.com")
	save(ana, projectProfile(f.App, ana), api.Object{"profile": api.Object{"full_name": "Ana"}}).Is(http.StatusOK)
	save(fine, projectProfile(f.App, fine), api.Object{"profile": api.Object{"full_name": "Fine", "display_name": "F"}}).Is(http.StatusOK)
	save(owner, platformProfile(owner), api.Object{}).Is(http.StatusOK)
	f.Exec(`UPDATE profiles SET outdated = TRUE WHERE actor_id = ANY($1)`, []string{ana.ID.String(), owner.ID.String()})

	outdated := func(who *api.Person, path string) []models.ActorProfile {
		t.Helper()
		return who.Call(http.MethodGet, path, nil).Read[struct{ Items []models.ActorProfile }](http.StatusOK).Items
	}
	if got := outdated(owner, f.Path("/profiles/outdated")); len(got) != 1 || got[0].ActorID != ana.ID {
		t.Errorf("the project has %+v, want ana's", got)
	}
	admin, support := f.Person("admin@example.com"), f.Person("support@example.com")
	for who, role := range map[*api.Person]models.PlatformRole{admin: models.PlatformRoleAdmin, support: models.PlatformRoleSupport} {
		_, err := f.DB.GivePlatformRole(t.Context(), db.GivePlatformRoleParams{ActorID: who.ID, Role: role})
		api.Must(t, "role", err)
	}
	if got := outdated(admin, "/profiles/outdated"); len(got) != 1 || got[0].ActorID != owner.ID {
		t.Errorf("the platform has %+v, want the owner's", got)
	}
	for _, who := range []*api.Person{owner, support} {
		who.Call(http.MethodGet, "/profiles/outdated", nil).Problem(http.StatusForbidden, "insufficient-role")
	}
}

// The platform's schema is in the binary. A deploy puts it back in the
// database, and brings the profiles saved with another one up to it.
func (s *Profiles) TestDeployUpdatesProfiles() {
	admin := s.ClientAs("admin@example.com")
	ana := s.ClientAs("ana@example.com")
	bia := s.ClientAs("bia@example.com")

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
	ana := s.ClientAs("ana@example.com")
	fits := s.Org(ana, "fits")
	broken := s.Org(ana, "broken")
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

func (s *Profiles) TestOnlyTheOwnerEditsAProfile() {
	ana := s.ClientAs("ana@example.com")
	bia := s.ClientAs("bia@example.com")

	body := models.UpsertProfileInput{Profile: json.RawMessage(`{}`)}
	_, problem := bia.UpsertPlatformProfile(ana.ID, body)
	s.IsProblem(problem, errs.ErrNotProfileOwner)
}
