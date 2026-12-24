package profiles

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/profileschemas"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
)

// ── helpers ───────────────────────────────────────────────────────────────

const (
	schemaV1 = `{"type":"object","required":["full_name"],"properties":{"full_name":{"type":"string"},"display_name":{"type":"string"}}}`
	schemaV2 = `{"type":"object","required":["full_name","display_name"],"properties":{"full_name":{"type":"string"},"display_name":{"type":"string"}}}`

	fitsV2     = `{"full_name":"Jane","display_name":"JD"}`
	fitsOnlyV1 = `{"full_name":"Jane"}`
)

// schemaV1Full is the OLD platform profile schema (more fields: tagline,
// location, full visibility block). schemaV2New is the NEW schema with
// fewer fields — both pasted verbatim from the reported incident.
var schemaV1Full = fixture("schema_v1_full.json")

// schemaV2New is the NEW schema: fewer fields than v1 — tagline and
// location are gone, visibility only keeps hideLegalName.
var schemaV2New = fixture("schema_v2_new.json")

// fullyFilledV1Profile is a profile with every v1 field filled in,
// including the fields v2 removed (tagline, location, visibility extras).
var fullyFilledV1Profile = fixture("fully_filled_v1_profile.json")

// fixture reads a JSON fixture from the feature's testdata, shared with
// the integration tests.
func fixture(name string) string {
	b, err := fs.ReadFile(os.DirFS("testdata"), name)
	if err != nil {
		panic(err)
	}
	return strings.TrimSpace(string(b))
}

// world is a project with an admin and a user, and the operations.
type world struct {
	*testseed.World

	t       *testing.T
	ops     *Operations
	project *models.Project
	admin   *models.Actor
	user    *models.Actor
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := testseed.New(t)
	f := &world{World: w, t: t, project: w.AProject("acme"), admin: w.Actor("admin@trieoh.com")}
	f.ops = New(Deps{DB: w.DB, Schemas: profileschemas.NewStore(w.DB), Authz: w.Authz})
	f.user = w.Actor("jane@acme.com", testseed.InProject(f.project.ID))
	w.ProjectMember(f.project, f.admin, models.ProjectRoleAdmin)
	return f
}

// schemas makes each of docs the scope's schema in turn: the last is the
// active one, at version len(docs).
func (w *world) schemas(projectID *uuid.UUID, docs ...string) {
	w.t.Helper()
	for _, doc := range docs {
		_, err := w.ops.Schemas.Upsert(context.Background(), sqlc.UpsertProfileSchemaParams{
			Scope: models.ProfileSchemaScopeActor, ProjectID: projectID, Schema: json.RawMessage(doc), Active: true,
		})
		if err != nil {
			w.t.Fatalf("seed schema: %v", err)
		}
	}
}

// profile stores actor's profile at a schema version.
func (w *world) profile(actor *models.Actor, doc string, version int, outdated bool) {
	w.t.Helper()
	_, err := w.DB.UpsertActorProfile(context.Background(), sqlc.UpsertActorProfileParams{
		ActorID: &actor.ID, Profile: json.RawMessage(doc), SchemaVersion: version, Outdated: outdated,
		Visibility: new(string(models.ProfileVisibilityPublic)),
	})
	if err != nil {
		w.t.Fatalf("seed profile: %v", err)
	}
}

func (w *world) stored(actor *models.Actor) *models.ActorProfile {
	w.t.Helper()
	p, err := w.DB.GetActorProfile(context.Background(), &actor.ID)
	if err != nil {
		w.t.Fatalf("read profile: %v", err)
	}
	return p
}

// read gets the user's profile as ctx, and reports whether that wrote it.
func (w *world) read(ctx context.Context) (got *models.ActorProfile, wrote bool) {
	w.t.Helper()
	const row = `SELECT xmin::text FROM profiles WHERE actor_id = $1`
	before := testseed.Read[string](w.World, row, w.user.ID)
	got, err := w.ops.GetProjectProfile(ctx, w.user.ID, w.project.ID)
	if err != nil {
		w.t.Fatalf("GetProfile: %v", err)
	}
	return got, testseed.Read[string](w.World, row, w.user.ID) != before
}

func (w *world) upsert(ctx context.Context, actor *models.Actor, doc string) (*models.ActorProfile, error) {
	return w.ops.UpsertProjectProfile(ctx, testseed.Caller(ctx), models.UpsertProfileInput{ActorID: actor.ID, Profile: json.RawMessage(doc)}, w.project.ID)
}

// ── on-demand migration on read ──────────────────────────────────────────

func TestGetProfileMigratesWhenNewerSchemaValid(t *testing.T) {
	w := newWorld(t)
	w.schemas(&w.project.ID, schemaV1, schemaV2)
	w.profile(w.user, fitsV2, 1, false)

	got, _ := w.read(testseed.As(w.admin))
	for _, p := range []*models.ActorProfile{got, w.stored(w.user)} {
		if p.SchemaVersion != 2 || p.Outdated {
			t.Fatalf("want migrated profile v2, got %+v", p)
		}
	}
}

func TestGetProfileFlagsWhenNewerSchemaInvalid(t *testing.T) {
	w := newWorld(t)
	w.schemas(&w.project.ID, schemaV1, schemaV2)
	w.profile(w.user, fitsOnlyV1, 1, false)

	got, _ := w.read(testseed.As(w.admin))
	for _, p := range []*models.ActorProfile{got, w.stored(w.user)} {
		// keep the current version, flag as outdated
		if p.SchemaVersion != 1 || !p.Outdated {
			t.Fatalf("want flagged profile, got %+v", p)
		}
	}
}

// A read writes only when the migration changes something.
func TestGetProfileSkipsMigration(t *testing.T) {
	for name, tc := range map[string]struct {
		seed     func(w *world)
		version  int
		outdated bool
	}{
		"when versions match": {func(w *world) {
			w.schemas(&w.project.ID, schemaV1, schemaV2)
			w.profile(w.user, fitsOnlyV1, 2, false)
		}, 2, false},
		"without a schema": {func(w *world) {
			w.profile(w.user, fitsOnlyV1, 1, false)
		}, 1, false},
		"when the schema is inactive": {func(w *world) {
			w.schemas(&w.project.ID, schemaV1, schemaV2)
			w.Exec(`UPDATE project_profile_schemas SET active = false`)
			w.ops.Schemas = profileschemas.NewStore(w.DB)
			w.profile(w.user, fitsOnlyV1, 1, false)
		}, 1, false},
		"when already flagged": {func(w *world) {
			w.schemas(&w.project.ID, schemaV1, schemaV2)
			w.profile(w.user, fitsOnlyV1, 1, true)
		}, 1, true},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			tc.seed(w)
			got, wrote := w.read(testseed.As(w.admin))
			if wrote {
				t.Error("the read wrote the profile")
			}
			if got.SchemaVersion != tc.version || got.Outdated != tc.outdated {
				t.Fatalf("want unchanged profile, got %+v", got)
			}
		})
	}
}

func TestGetPlatformProfileMigratesWithPlatformSchema(t *testing.T) {
	w := newWorld(t)
	// The project's schema has nothing to do with a platform profile.
	w.schemas(&w.project.ID, schemaV1, schemaV2, schemaV1)
	w.schemas(nil, schemaV1, schemaV2)
	w.profile(w.admin, fitsV2, 1, false)

	got, err := w.ops.GetPlatformProfile(testseed.As(w.admin), w.admin.ID)
	if err != nil {
		t.Fatalf("GetPlatformProfile: %v", err)
	}
	if got.SchemaVersion != 2 || w.stored(w.admin).SchemaVersion != 2 {
		t.Fatalf("want migrated profile v2, got %+v", got)
	}
}

// ── project user vs project member ────────────────────────────────────────

// Neither the user nor another user of the project is a member of it.
func TestGetProfileNeedsNoMembership(t *testing.T) {
	w := newWorld(t)
	w.profile(w.user, fitsOnlyV1, 1, false)
	other := w.Actor("other@acme.com", testseed.InProject(w.project.ID))
	for name, ctx := range map[string]context.Context{
		"self": testseed.As(w.user), "another user of the project": testseed.As(other), "anonymous": context.Background(),
	} {
		got, _ := w.read(ctx)
		if got.ActorID != w.user.ID {
			t.Fatalf("%s: want the user's profile, got %+v", name, got)
		}
	}
}

// ── project-scope enforcement ─────────────────────────────────────────────

func TestGetProfileReturnsNotFoundForInaccessibleOrCrossProjectActor(t *testing.T) {
	w := newWorld(t)
	stranger := w.Actor("stranger@other.com", testseed.InProject(w.AProject("other").ID))
	w.profile(stranger, fitsOnlyV1, 1, false)

	_, err := w.ops.GetProjectProfile(testseed.As(w.admin), stranger.ID, w.project.ID)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("want not-found for cross-project or private actor, got %v", err)
	}
}

func TestUpsertProfileDeniesCrossProjectActor(t *testing.T) {
	w := newWorld(t)
	stranger := w.Actor("stranger@other.com", testseed.InProject(w.AProject("other").ID))

	_, err := w.upsert(testseed.As(w.admin), stranger, fitsOnlyV1)
	if !errors.Is(err, errs.ErrActorOutsideProject) {
		t.Fatalf("want forbidden for cross-project actor, got %v", err)
	}
}

func TestUpsertProfileDeniesMemberUpdatingOthers(t *testing.T) {
	w := newWorld(t)
	member := w.Actor("member@trieoh.com")
	w.ProjectMember(w.project, member, models.ProjectRoleMember)

	_, err := w.upsert(testseed.As(member), w.user, fitsOnlyV1)
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("want forbidden for member updating another member's profile, got %v", err)
	}
}

// ── upsert stamps the active schema version ──────────────────────────────

func TestUpsertProfileByAnAdminStampsSchemaVersion(t *testing.T) {
	w := newWorld(t)
	w.schemas(&w.project.ID, schemaV1, schemaV2, schemaV1)

	_, err := w.upsert(testseed.As(w.admin), w.user, fitsV2)
	if err != nil {
		t.Fatalf("UpsertProfile: %v", err)
	}
	if p := w.stored(w.user); p.SchemaVersion != 3 || p.Outdated {
		t.Fatalf("want profile stamped v3, not outdated, got %+v", p)
	}
}

// ── list outdated profiles ────────────────────────────────────────────────

// Each scope lists its own.
func TestListOutdatedProfiles(t *testing.T) {
	w := newWorld(t)
	w.profile(w.user, fitsOnlyV1, 1, true)
	w.profile(w.admin, fitsOnlyV1, 1, true)
	fine := w.Actor("fine@acme.com", testseed.InProject(w.project.ID))
	w.profile(fine, fitsV2, 2, false)

	inProject, err := w.ops.ListOutdatedProjectProfiles(testseed.As(w.admin), w.project.ID)
	if err != nil {
		t.Fatalf("ListOutdatedProjectProfiles: %v", err)
	}
	if len(inProject) != 1 || inProject[0].ActorID != w.user.ID {
		t.Fatalf("want the user's, got %+v", inProject)
	}
	w.PlatformRole(w.admin, models.PlatformRoleAdmin)
	onPlatform, err := w.ops.ListOutdatedPlatformProfiles(testseed.As(w.admin))
	if err != nil {
		t.Fatalf("ListOutdatedPlatformProfiles: %v", err)
	}
	if len(onPlatform) != 1 || onPlatform[0].ActorID != w.admin.ID {
		t.Fatalf("want the admin's, got %+v", onPlatform)
	}
}

func TestListOutdatedProjectProfilesRequiresAdmin(t *testing.T) {
	w := newWorld(t)
	member := w.Actor("member@trieoh.com")
	w.ProjectMember(w.project, member, models.ProjectRoleMember)

	_, err := w.ops.ListOutdatedProjectProfiles(testseed.As(member), w.project.ID)
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("want forbidden for member, got %v", err)
	}
}

// The list shows private profiles, so having an account isn't enough.
func TestListOutdatedPlatformProfilesRequiresAdmin(t *testing.T) {
	w := newWorld(t)
	support := w.Actor("support@trieoh.com")
	w.PlatformRole(support, models.PlatformRoleSupport)

	for name, caller := range map[string]*models.Actor{"no role": w.Actor("member@trieoh.com"), "support": support} {
		_, err := w.ops.ListOutdatedPlatformProfiles(testseed.As(caller))
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("%s: want forbidden, got %v", name, err)
		}
	}
}

// ── reproduction: schema shrinks from v1 to v2 ──────────────────────────

// TestGetProfileAfterSchemaShrinksV1ToV2 pins the on-demand auto-migration
// for the reported incident:
//
//  1. active schema is v1 (old, more fields)
//  2. user profile is set fully filled out per v1
//  3. schema is updated to v2 (fewer fields)
//  4. GET the user profile
//
// Expected: the v1 document is migrated on read — the fields v2 forbids
// (tagline, location, visibility extras) are dropped, the document is
// persisted as schema_version 2 and NOT outdated. The user does nothing;
// only a missing required field falls through to admin resolution
// (outdated=true).
func TestGetProfileAfterSchemaShrinksV1ToV2(t *testing.T) {
	w := newWorld(t)
	self := testseed.As(w.user)

	// step 1 — schema is v1 (old shape, more fields)
	w.schemas(&w.project.ID, schemaV1Full)

	// step 2 — user profile fully filled out per v1
	_, err := w.upsert(self, w.user, fullyFilledV1Profile)
	if err != nil {
		t.Fatalf("step 2 UpsertProfile: %v", err)
	}
	if p := w.stored(w.user); p.SchemaVersion != 1 {
		t.Fatalf("step 2: want stamped schema_version=1, got %+v", p)
	}

	// step 3 — schema updated to v2 (fewer fields)
	w.schemas(&w.project.ID, schemaV2New)

	// step 4 — GET the profile: must auto-migrate the document to v2
	got, _ := w.read(self)
	if got.SchemaVersion != 2 || got.Outdated {
		t.Fatalf("step 4: want migrated profile v2 not outdated, got %+v", got)
	}

	// the document was rewritten on read: v1-only fields dropped, kept intact
	migrated := w.stored(w.user)
	if migrated.SchemaVersion != 2 || migrated.Outdated {
		t.Fatalf("step 4: want persisted v2 not outdated, got %+v", migrated)
	}
	var doc map[string]any
	err = json.Unmarshal(migrated.Profile, &doc)
	if err != nil {
		t.Fatalf("unmarshal migrated profile: %v", err)
	}
	if _, ok := doc["tagline"]; ok {
		t.Fatalf("migrated doc must drop tagline, got %s", migrated.Profile)
	}
	if _, ok := doc["location"]; ok {
		t.Fatalf("migrated doc must drop location, got %s", migrated.Profile)
	}
	vis, _ := doc["visibility"].(map[string]any)
	if _, ok := vis["hideSocials"]; ok {
		t.Fatalf("migrated doc must drop hideSocials, got %s", migrated.Profile)
	}
	if vis["hideLegalName"] != true {
		t.Fatalf("migrated doc must keep hideLegalName, got %s", migrated.Profile)
	}
	if doc["legalName"] != "Jane Doe" {
		t.Fatalf("migrated doc must keep legalName, got %s", migrated.Profile)
	}
}

func TestGetPlatformProfileRejectsProjectActor(t *testing.T) {
	w := newWorld(t)
	w.schemas(nil, schemaV1, schemaV2)
	w.profile(w.user, fitsV2, 1, false)

	_, err := w.ops.GetPlatformProfile(testseed.As(w.admin), w.user.ID)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("want not-found for a project actor on the platform route, got %v", err)
	}
	if p := w.stored(w.user); p.SchemaVersion != 1 {
		t.Fatalf("the refused read migrated the profile to v%d", p.SchemaVersion)
	}
}
