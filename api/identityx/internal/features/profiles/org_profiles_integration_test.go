package profiles_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/internal/features/profiles"
	"IdentityX/internal/profileschemas"
	"IdentityX/internal/testseed"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
)

func seedActor(t *testing.T, queries *db.DB, email string) *models.Actor {
	t.Helper()
	actor, err := queries.RegisterActor(context.Background(), db.RegisterActorParams{AuthMethod: models.PasswordAuthMethod, Email: &email, Type: models.HumanActorType})
	if err != nil {
		t.Fatalf("register actor %s: %v", email, err)
	}
	return actor
}

func seedOrg(t *testing.T, queries *db.DB, ownerID uuid.UUID, name, slug string, vis models.ProfileVisibility) *models.Organization {
	t.Helper()
	ctx := context.Background()
	org, err := queries.CreateOrganization(ctx, db.CreateOrganizationParams{
		OwnerID: &ownerID, Name: name, Slug: slug, Visibility: vis,
	})
	if err != nil {
		t.Fatalf("create org %s: %v", slug, err)
	}
	err = queries.AddOrganizationMember(ctx, db.AddOrganizationMemberParams{ActorID: ownerID, OrganizationID: org.ID, Role: models.OrganizationRoleOwner})
	if err != nil {
		t.Fatalf("add org owner %s: %v", slug, err)
	}
	return org
}

func testOps(w *testseed.World) *profiles.Operations {
	return profiles.New(profiles.Deps{DB: w.DB, Schemas: profileschemas.NewStore(w.DB), Authz: w.Authz})
}

func newProfilesFixture(t *testing.T) (*db.DB, *profiles.Operations) {
	t.Helper()
	w := testseed.New(t)
	ops := testOps(w)
	return w.DB, ops
}

// orgProfile is an organization's profile as the database has it.
func orgProfile(w *testseed.World, orgID uuid.UUID) (profile string, version int, outdated bool) {
	of := func(column string) string { return "SELECT " + column + " FROM profiles WHERE organization_id = $1" }
	return testseed.Read[string](w, of("profile::text"), orgID), testseed.Read[int](w, of("schema_version"), orgID), testseed.Read[bool](w, of("outdated"), orgID)
}

// syncOrgSchema does what startup does with the organization schema.
func syncOrgSchema(ctx context.Context, queries *db.DB, ops *profiles.Operations, schema json.RawMessage) error {
	in := profiles.OrganizationSchema()
	in.Schema = schema
	active, err := queries.UpsertProfileSchema(ctx, in)
	if err != nil {
		return err
	}
	behind, err := queries.ListOrgProfilesBehindActive(ctx)
	if err != nil {
		return err
	}
	return ops.MigrateOrgProfiles(ctx, active, behind)
}

func TestSyncOrganizationSchemaAndAutoMigrationRealDB(t *testing.T) {
	ctx := context.Background()
	w := testseed.New(t)
	r := w.DB
	ops := testOps(w)

	// Upsert a platform actor schema first to prove ('actor', NULL) and ('organization', NULL) coexist.
	_, err := r.UpsertProfileSchema(ctx, db.UpsertProfileSchemaParams{
		Scope:  models.ProfileSchemaScopeActor,
		Schema: json.RawMessage(`{"type":"object","properties":{"bio":{"type":"string"}}}`),
		Active: true})
	if err != nil {
		t.Fatalf("upsert actor platform schema: %v", err)
	}

	err = syncOrgSchema(ctx, r, ops, profiles.OrganizationSchema().Schema)
	if err != nil {
		t.Fatalf("first sync: %v", err)
	}
	err = syncOrgSchema(ctx, r, ops, profiles.OrganizationSchema().Schema)
	if err != nil {
		t.Fatalf("second sync: %v", err)
	}
	orgSchema, err := r.GetProfileSchema(ctx, db.GetProfileSchemaParams{Scope: models.ProfileSchemaScopeOrganization, ProjectID: nil})
	if err != nil || orgSchema.Version != 1 || orgSchema.Scope != models.ProfileSchemaScopeOrganization {
		t.Fatalf("want org schema v1 scope=organization, got %+v err=%v", orgSchema, err)
	}

	owner := seedActor(t, r, "sync-owner@trieoh.com")
	orgPrune := seedOrg(t, r, owner.ID, "Prune Org", "prune-org", models.ProfileVisibilityPublic)
	orgValid := seedOrg(t, r, owner.ID, "Valid Org", "valid-org", models.ProfileVisibilityPublic)

	_, err = r.UpdateOrganizationProfile(ctx, db.UpdateOrganizationProfileParams{
		OrganizationID: &orgPrune.ID,
		Profile:        json.RawMessage(`{"description":"hello","location":"SP"}`),
		SchemaVersion:  1,
	})
	if err != nil {
		t.Fatalf("update orgPrune: %v", err)
	}
	_, err = r.UpdateOrganizationProfile(ctx, db.UpdateOrganizationProfileParams{
		OrganizationID: &orgValid.ID,
		Profile:        json.RawMessage(`{"description":"stays valid"}`),
		SchemaVersion:  1,
	})
	if err != nil {
		t.Fatalf("update orgValid: %v", err)
	}

	t.Run("v2 prunes removed field and bumps valid profiles", func(t *testing.T) {
		assertSyncV2PrunesAndBumps(ctx, t, w, ops, orgPrune.ID, orgValid.ID)
	})
	t.Run("v3 with new required field flags profiles outdated", func(t *testing.T) {
		assertSyncV3FlagsOutdated(ctx, t, w, ops, orgValid.ID)
	})
}

func assertSyncV2PrunesAndBumps(ctx context.Context, t *testing.T, w *testseed.World, ops *profiles.Operations, orgPruneID, orgValidID uuid.UUID) {
	t.Helper()
	v2Schema := json.RawMessage(`{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"type": "object",
		"additionalProperties": false,
		"properties": {"description": {"type": "string", "maxLength": 500}}
	}`)
	err := syncOrgSchema(ctx, w.DB, ops, v2Schema)
	if err != nil {
		t.Fatalf("sync v2: %v", err)
	}
	pruned, version, outdated := orgProfile(w, orgPruneID)
	if version != 2 || outdated {
		t.Fatalf("orgPrune want v2 outdated=false, got v%d outdated=%v", version, outdated)
	}
	var doc map[string]any
	err = json.Unmarshal([]byte(pruned), &doc)
	if err != nil {
		t.Fatalf("unmarshal pruned doc: %v", err)
	}
	if _, hasLoc := doc["location"]; hasLoc || doc["description"] != "hello" {
		t.Fatalf("unexpected pruned doc: %s", pruned)
	}
	_, version, outdated = orgProfile(w, orgValidID)
	if version != 2 || outdated {
		t.Fatalf("orgValid want v2 outdated=false, got v%d outdated=%v", version, outdated)
	}
}

func assertSyncV3FlagsOutdated(ctx context.Context, t *testing.T, w *testseed.World, ops *profiles.Operations, orgValidID uuid.UUID) {
	t.Helper()
	v3Schema := json.RawMessage(`{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"type": "object",
		"additionalProperties": false,
		"required": ["website"],
		"properties": {
			"description": {"type": "string"},
			"website": {"type": "string", "format": "uri"}
		}
	}`)
	err := syncOrgSchema(ctx, w.DB, ops, v3Schema)
	if err != nil {
		t.Fatalf("sync v3: %v", err)
	}
	_, version, outdated := orgProfile(w, orgValidID)
	if version != 2 || !outdated {
		t.Fatalf("orgValid after v3 want v2 outdated=true, got v%d outdated=%v", version, outdated)
	}
}

// syncPlatformSchema does what startup does with the platform actor schema.
func syncPlatformSchema(ctx context.Context, queries *db.DB, ops *profiles.Operations, schema json.RawMessage) error {
	in := profiles.PlatformSchema()
	in.Schema = schema
	active, err := queries.UpsertProfileSchema(ctx, in)
	if err != nil {
		return err
	}
	behind, err := queries.ListPlatformActorProfilesBehindActive(ctx)
	if err != nil {
		return err
	}
	return ops.MigratePlatformProfiles(ctx, active, behind)
}

func TestSyncPlatformProfileSchemaAndAutoMigrationRealDB(t *testing.T) {
	ctx := context.Background()
	w := testseed.New(t)
	r := w.DB
	ops := testOps(w)

	err := syncPlatformSchema(ctx, r, ops, profiles.PlatformSchema().Schema)
	if err != nil {
		t.Fatalf("first sync: %v", err)
	}
	err = syncPlatformSchema(ctx, r, ops, profiles.PlatformSchema().Schema)
	if err != nil {
		t.Fatalf("second sync: %v", err)
	}
	actorSchema, err := r.GetProfileSchema(ctx, db.GetProfileSchemaParams{Scope: models.ProfileSchemaScopeActor, ProjectID: nil})
	if err != nil || actorSchema.Version != 1 || actorSchema.Scope != models.ProfileSchemaScopeActor {
		t.Fatalf("want platform actor schema v1, got %+v err=%v", actorSchema, err)
	}

	actorPrune := seedActor(t, r, "sync-prune@trieoh.com")
	actorValid := seedActor(t, r, "sync-valid@trieoh.com")
	_, err = r.UpsertActorProfile(ctx, db.UpsertActorProfileParams{
		ActorID: &actorPrune.ID, Visibility: new(string(models.ProfileVisibilityPublic)),
		Profile: json.RawMessage(`{"bio":"hello","location":"SP"}`), SchemaVersion: 1,
	})
	if err != nil {
		t.Fatalf("upsert actorPrune: %v", err)
	}
	_, err = r.UpsertActorProfile(ctx, db.UpsertActorProfileParams{
		ActorID: &actorValid.ID, Visibility: new(string(models.ProfileVisibilityPublic)),
		Profile: json.RawMessage(`{"bio":"stays valid"}`), SchemaVersion: 1,
	})
	if err != nil {
		t.Fatalf("upsert actorValid: %v", err)
	}

	t.Run("v2 prunes removed field and bumps valid profiles", func(t *testing.T) {
		assertPlatformSyncV2PrunesAndBumps(ctx, t, w, ops, actorPrune.ID, actorValid.ID)
	})
	t.Run("v3 with new required field flags profiles outdated", func(t *testing.T) {
		assertPlatformSyncV3FlagsOutdated(ctx, t, w, ops, actorValid.ID)
	})
}

func assertPlatformSyncV2PrunesAndBumps(ctx context.Context, t *testing.T, w *testseed.World, ops *profiles.Operations, actorPruneID, actorValidID uuid.UUID) {
	t.Helper()
	v2Schema := json.RawMessage(`{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"type": "object",
		"additionalProperties": false,
		"properties": {"bio": {"type": "string", "maxLength": 500}}
	}`)
	err := syncPlatformSchema(ctx, w.DB, ops, v2Schema)
	if err != nil {
		t.Fatalf("sync v2: %v", err)
	}
	gotPrune, err := w.DB.GetActorProfile(ctx, &actorPruneID)
	if err != nil || gotPrune.SchemaVersion != 2 || gotPrune.Outdated {
		t.Fatalf("actorPrune want v2 outdated=false, got %+v err=%v", gotPrune, err)
	}
	var doc map[string]any
	err = json.Unmarshal(gotPrune.Profile, &doc)
	if err != nil {
		t.Fatalf("unmarshal pruned doc: %v", err)
	}
	if _, hasLoc := doc["location"]; hasLoc || doc["bio"] != "hello" {
		t.Fatalf("unexpected pruned doc: %s", gotPrune.Profile)
	}
	gotValid, err := w.DB.GetActorProfile(ctx, &actorValidID)
	if err != nil || gotValid.SchemaVersion != 2 || gotValid.Outdated {
		t.Fatalf("actorValid want v2 outdated=false, got %+v err=%v", gotValid, err)
	}
}

func assertPlatformSyncV3FlagsOutdated(ctx context.Context, t *testing.T, w *testseed.World, ops *profiles.Operations, actorValidID uuid.UUID) {
	t.Helper()
	v3Schema := json.RawMessage(`{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"type": "object",
		"additionalProperties": false,
		"required": ["website"],
		"properties": {
			"bio": {"type": "string"},
			"website": {"type": "string", "format": "uri"}
		}
	}`)
	err := syncPlatformSchema(ctx, w.DB, ops, v3Schema)
	if err != nil {
		t.Fatalf("sync v3: %v", err)
	}
	gotOutdated, err := w.DB.GetActorProfile(ctx, &actorValidID)
	if err != nil || gotOutdated.SchemaVersion != 2 || !gotOutdated.Outdated {
		t.Fatalf("actorValid after v3 want v2 outdated=true, got %+v err=%v", gotOutdated, err)
	}
}

type handleFixture struct {
	ops         *profiles.Operations
	ownerID     uuid.UUID
	privOrgID   uuid.UUID
	ownerCtx    context.Context
	outsiderCtx context.Context
	actorHandle string
	logo        string
}

func newHandleFixture(t *testing.T) *handleFixture {
	t.Helper()
	ctx := context.Background()
	r, ops := newProfilesFixture(t)

	owner := seedActor(t, r, "owner@trieoh.com")
	outsider := seedActor(t, r, "outsider@trieoh.com")

	actorHandle := "alice-dev"
	_, err := r.UpsertActorProfile(ctx, db.UpsertActorProfileParams{
		ActorID: &owner.ID, Handle: &actorHandle, Visibility: new(string(models.ProfileVisibilityPublic)),
		Profile: json.RawMessage(`{}`), SchemaVersion: 1})
	if err != nil {
		t.Fatalf("upsert actor profile: %v", err)
	}

	pubOrg := seedOrg(t, r, owner.ID, "Public Labs", "public-labs", models.ProfileVisibilityPublic)
	privOrg := seedOrg(t, r, owner.ID, "Secret Labs", "secret-labs", models.ProfileVisibilityPrivate)

	logo := "https://cdn.example.com/logo.png"
	_, err = r.CreateProject(ctx, db.CreateProjectParams{
		OrganizationID: &pubOrg.ID,
		OwnerID:        new(owner.ID),
		Name:           "Pub App",
		LogoUrl:        &logo,
		BrandSlug:      "pubapp",
		Metadata:       json.RawMessage(`{"secret":"nope"}`),
	})
	if err != nil {
		t.Fatalf("create pub project: %v", err)
	}
	_, err = r.CreateProject(ctx, db.CreateProjectParams{
		OrganizationID: &privOrg.ID,
		OwnerID:        new(owner.ID),
		Name:           "Priv App",
		BrandSlug:      "privapp",
		Metadata:       json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("create priv project: %v", err)
	}

	return &handleFixture{
		ops:         ops,
		ownerID:     owner.ID,
		privOrgID:   privOrg.ID,
		ownerCtx:    models.WithIdentity(ctx, &models.Identity{Sub: models.Subject{ID: owner.ID, Type: models.HumanActorType}}),
		outsiderCtx: models.WithIdentity(ctx, &models.Identity{Sub: models.Subject{ID: outsider.ID, Type: models.HumanActorType}}),
		actorHandle: actorHandle,
		logo:        logo,
	}
}

func TestHandleResolutionPublicProjectsAndAvailabilityRealDB(t *testing.T) {
	f := newHandleFixture(t)
	t.Run("by-handle with organization filter", f.testByHandleFilter)
	t.Run("private org visibility", f.testPrivateOrgVisibility)
	t.Run("public org projects", f.testPublicOrgProjects)
	t.Run("handle availability", f.testHandleAvailability)
}

func (f *handleFixture) testByHandleFilter(t *testing.T) {
	ctx := context.Background()
	orgTrue, orgFalse := new(true), new(false)
	gotActor, err := f.ops.GetProfileByHandle(ctx, f.actorHandle, nil)
	if err != nil || gotActor.Kind != models.ProfileKindActor || gotActor.ActorID == nil || *gotActor.ActorID != f.ownerID {
		t.Fatalf("actor lookup failed: %+v err=%v", gotActor, err)
	}
	gotPub, err := f.ops.GetProfileByHandle(ctx, "public-labs", nil)
	if err != nil || gotPub.Kind != models.ProfileKindOrganization || gotPub.Name == nil || *gotPub.Name != "Public Labs" {
		t.Fatalf("public org lookup failed: %+v err=%v", gotPub, err)
	}
	_, err = f.ops.GetProfileByHandle(ctx, f.actorHandle, orgTrue)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("actor with organization=true want 404, got %v", err)
	}
	_, err = f.ops.GetProfileByHandle(ctx, "public-labs", orgFalse)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("org with organization=false want 404, got %v", err)
	}
}

func (f *handleFixture) testPrivateOrgVisibility(t *testing.T) {
	ctx := context.Background()
	orgTrue := new(true)
	_, err := f.ops.GetProfileByHandle(ctx, "secret-labs", nil)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("anon want 404, got %v", err)
	}
	_, err = f.ops.GetProfileByHandle(f.outsiderCtx, "secret-labs", orgTrue)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("outsider want 404, got %v", err)
	}
	gotPriv, err := f.ops.GetProfileByHandle(f.ownerCtx, "secret-labs", orgTrue)
	if err != nil || gotPriv.OrganizationID == nil || *gotPriv.OrganizationID != f.privOrgID {
		t.Fatalf("member lookup failed: %+v err=%v", gotPriv, err)
	}
}

func (f *handleFixture) testPublicOrgProjects(t *testing.T) {
	ctx := context.Background()
	pubProjs, err := f.ops.ListPublicOrgProjects(ctx, "public-labs")
	if err != nil || len(pubProjs) != 1 || pubProjs[0].LogoURL == nil || *pubProjs[0].LogoURL != f.logo {
		t.Fatalf("public org projects failed: %+v err=%v", pubProjs, err)
	}
	_, err = f.ops.ListPublicOrgProjects(f.outsiderCtx, "secret-labs")
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("private outsider want 404, got %v", err)
	}
	privProjs, err := f.ops.ListPublicOrgProjects(f.ownerCtx, "secret-labs")
	if err != nil || len(privProjs) != 1 || privProjs[0].Name != "Priv App" {
		t.Fatalf("private member projects failed: %+v err=%v", privProjs, err)
	}
	shown, err := f.ops.ListPublicOrgProjects(ctx, f.actorHandle)
	if err != nil || len(shown) != 0 {
		t.Fatalf("a person's profile that shows no project: %+v err=%v", shown, err)
	}
	_, err = f.ops.ListPublicOrgProjects(ctx, "nobody-here")
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("unknown handle want 404, got %v", err)
	}
}

func (f *handleFixture) testHandleAvailability(t *testing.T) {
	cases := []struct {
		handle string
		want   bool
	}{
		{"fresh-handle", true},
		{"public-labs", false},
		{"secret-labs", false},
		{f.actorHandle, false},
		{"Bad Handle!", false},
		{"a", false},
		{"admin", false},
		{"me", false},
	}
	for _, tc := range cases {
		avail, err := f.ops.CheckHandleAvailability(f.ownerCtx, tc.handle)
		if err != nil {
			t.Fatalf("CheckHandleAvailability(%q): %v", tc.handle, err)
		}
		if avail.Available != tc.want {
			t.Errorf("CheckHandleAvailability(%q) = %v, want %v", tc.handle, avail.Available, tc.want)
		}
	}
}
