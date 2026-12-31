package profiles_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"slices"
	"testing"

	"IdentityX/gen/db"
	"IdentityX/internal/features/profiles"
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

// The schemas of the platform are in the binary: one with another starts by
// bringing the profiles up to it.
func TestStartingWithAnotherSchema(t *testing.T) {
	f := api.New(t)
	ana, bia := f.Person("ana@example.com"), f.Person("bia@example.com")
	anas, bias := f.Org(ana, "anas-org"), f.Org(bia, "bias-org")
	save(ana, platformProfile(ana), api.Object{"profile": api.Object{"bio": "hello", "location": "SP"}}).Is(http.StatusOK)
	save(bia, platformProfile(bia), api.Object{"profile": api.Object{"bio": "hello"}}).Is(http.StatusOK)
	ana.Call(http.MethodPut, api.OrgPath(anas, "/profile"), api.Object{"profile": api.Object{"description": "hello", "location": "SP"}}).Is(http.StatusOK)
	bia.Call(http.MethodPut, api.OrgPath(bias, "/profile"), api.Object{"profile": api.Object{"description": "hello"}}).Is(http.StatusOK)

	type row struct {
		doc      map[string]any
		version  int
		outdated bool
	}
	read := func(where string) row {
		t.Helper()
		var r row
		var doc json.RawMessage
		api.Must(t, "read a profile", f.Pool.QueryRow(t.Context(), `SELECT profile, schema_version, outdated FROM profiles WHERE `+where).Scan(&doc, &r.version, &r.outdated))
		r.doc = fields(t, doc)
		return r
	}
	for _, tc := range []struct {
		name, kept string
		start      func(schema string) error
		both       []string
	}{
		{"people", "bio", func(schema string) error { return startWithPlatform(t.Context(), f, schema) },
			[]string{`actor_id = '` + ana.ID.String() + `'`, `actor_id = '` + bia.ID.String() + `'`}},
		{"organizations", "description", func(schema string) error { return startWithOrganization(t.Context(), f, schema) },
			[]string{`organization_id = '` + anas.ID.String() + `'`, `organization_id = '` + bias.ID.String() + `'`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api.Must(t, "fewer fields", tc.start(`{"type":"object","additionalProperties":false,"properties":{"`+tc.kept+`":{"type":"string"}}}`))
			for _, where := range tc.both {
				got := read(where)
				if got.version != 2 || got.outdated || !slices.Equal(slices.Collect(maps.Keys(got.doc)), []string{tc.kept}) {
					t.Errorf("with fewer fields: %+v", got)
				}
			}
			api.Must(t, "one more required", tc.start(`{"type":"object","additionalProperties":false,"required":["website"],
				"properties":{"`+tc.kept+`":{"type":"string"},"website":{"type":"string"}}}`))
			for _, where := range tc.both {
				if got := read(where); got.version != 2 || !got.outdated {
					t.Errorf("with one more required: %+v", got)
				}
			}
		})
	}
}

// startWithPlatform and startWithOrganization do what starting does.
func startWithPlatform(ctx context.Context, f *api.API, schema string) error {
	in := profiles.PlatformSchema()
	in.Schema = json.RawMessage(schema)
	active, err := f.DB.UpsertProfileSchema(ctx, in)
	if err != nil {
		return err
	}
	behind, err := f.DB.ListPlatformActorProfilesBehindActive(ctx)
	if err != nil {
		return err
	}
	return f.Profiles.MigratePlatformProfiles(ctx, active, behind)
}

func startWithOrganization(ctx context.Context, f *api.API, schema string) error {
	in := profiles.OrganizationSchema()
	in.Schema = json.RawMessage(schema)
	active, err := f.DB.UpsertProfileSchema(ctx, in)
	if err != nil {
		return err
	}
	behind, err := f.DB.ListOrgProfilesBehindActive(ctx)
	if err != nil {
		return err
	}
	return f.Profiles.MigrateOrgProfiles(ctx, active, behind)
}
