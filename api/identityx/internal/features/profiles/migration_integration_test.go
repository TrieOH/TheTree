package profiles_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"strings"
	"testing"
	"uuid"

	"github.com/TrieOH/ts/kit/values"

	"IdentityX/internal/features/profiles"
	"IdentityX/internal/profileschemas"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"
)

// TestGetPlatformProfileAfterSchemaShrinksV1ToV2RealDB pins the on-demand
// auto-migration against a real Postgres (testcontainers), walking the
// exact sequence through the real repos and services:
//
//  1. active schema is v1 (old, more fields)
//  2. user profile is set fully filled out per v1
//  3. schema is updated to v2 (fewer fields)
//  4. GET the user profile
//
// Expected: the v1 document is migrated on read — the fields v2 forbids
// (tagline, location, visibility extras) are dropped, the document is
// persisted as schema_version 2 and NOT outdated. The user does nothing;
// only a missing required field falls through to admin resolution.
func TestGetPlatformProfileAfterSchemaShrinksV1ToV2RealDB(t *testing.T) {
	w := testseed.New(t)

	ctx := context.Background()
	ops, schemas := testOps(w)

	// platform-scoped actor (project_id NULL), like a Univents member
	email := new("jane@trieoh.com")
	actor, err := w.DB.RegisterActor(ctx, sqlc.RegisterActorParams{
		ProjectID:  nil,
		AuthMethod: "password",
		Email:      email,
		Type:       models.HumanActorType,
	})
	if err != nil {
		t.Fatalf("RegisterActor: %v", err)
	}
	actorID := actor.ID

	// step 1 — schema is v1 (old shape, more fields)
	v1, err := schemas.Upsert(ctx, sqlc.UpsertProfileSchemaParams{
		Scope:     models.ProfileSchemaScopeActor,
		ProjectID: nil,
		Schema:    json.RawMessage(schemaV1Full),
		Active:    true,
	})
	if err != nil {
		t.Fatalf("step 1 upsert schema v1: %v", err)
	}
	t.Logf("step 1: schema v1 active (version=%d)", v1.Version)

	// step 2 — user profile fully filled out per v1
	upserted, err := ops.UpsertPlatformProfile(testIdentityFor(actorID), testseed.Caller(testIdentityFor(actorID)), models.UpsertProfileInput{
		ActorID: actorID,
		Profile: json.RawMessage(fullyFilledV1Profile),
	})
	if err != nil {
		t.Fatalf("step 2 UpsertPlatformProfile: %v", err)
	}
	t.Logf("step 2: profile fully filled per v1, stamped schema_version=%d outdated=%t",
		upserted.SchemaVersion, upserted.Outdated)

	// step 3 — schema updated to v2 (fewer fields)
	v2, err := schemas.Upsert(ctx, sqlc.UpsertProfileSchemaParams{
		Scope:     models.ProfileSchemaScopeActor,
		ProjectID: nil,
		Schema:    json.RawMessage(schemaV2New),
		Active:    true,
	})
	if err != nil {
		t.Fatalf("step 3 upsert schema v2: %v", err)
	}
	t.Logf("step 3: schema updated to v%d (fewer fields)", v2.Version)

	// step 4 — GET the user profile: must auto-migrate the document to v2
	got, err := ops.GetPlatformProfile(testIdentityFor(actorID), actorID)
	if err != nil {
		t.Fatalf("step 4 GetPlatformProfile: %v", err)
	}
	t.Logf("step 4: GET returned schema_version=%d outdated=%t", got.SchemaVersion, got.Outdated)
	if got.SchemaVersion != 2 || got.Outdated {
		t.Fatalf("step 4: want migrated profile v2 not outdated, got %+v", got)
	}

	// raw persisted state, straight from the repo (no on-read migration)
	raw, err := w.DB.GetActorProfile(ctx, &actorID)
	if err != nil {
		t.Fatalf("step 4 read back: %v", err)
	}
	t.Logf("        persisted: schema_version=%d outdated=%t", raw.SchemaVersion, raw.Outdated)
	if raw.SchemaVersion != 2 || raw.Outdated {
		t.Fatalf("persisted: want v2 not outdated, got %+v", raw)
	}

	// the stored document was rewritten: v1-only fields dropped, kept intact
	var doc map[string]any
	err = json.Unmarshal(raw.Profile, &doc)
	if err != nil {
		t.Fatalf("unmarshal persisted profile: %v", err)
	}
	if _, ok := doc["tagline"]; ok {
		t.Fatalf("migrated doc must drop tagline, got %s", raw.Profile)
	}
	if _, ok := doc["location"]; ok {
		t.Fatalf("migrated doc must drop location, got %s", raw.Profile)
	}
	vis, _ := doc["visibility"].(map[string]any)
	if len(vis) != 1 || vis["hideLegalName"] != true {
		t.Fatalf("migrated doc must keep only hideLegalName, got %s", raw.Profile)
	}
	if doc["legalName"] != "Jane Doe" {
		t.Fatalf("migrated doc must keep legalName, got %s", raw.Profile)
	}
}

// TestGetPlatformProfileFlagsWhenV2AddsRequiredFieldRealDB pins the other
// side of on-demand migration against a real Postgres: when the new schema
// requires a field the old document cannot provide, pruning cannot help, so
// the profile keeps its version and is flagged outdated for admin
// resolution instead of being stamped v2.
func TestGetPlatformProfileFlagsWhenV2AddsRequiredFieldRealDB(t *testing.T) {
	w := testseed.New(t)

	ctx := context.Background()
	ops, schemas := testOps(w)

	email := new("jane@trieoh.com")
	actor, err := w.DB.RegisterActor(ctx, sqlc.RegisterActorParams{
		ProjectID:  nil,
		AuthMethod: "password",
		Email:      email,
		Type:       models.HumanActorType,
	})
	if err != nil {
		t.Fatalf("RegisterActor: %v", err)
	}
	actorID := actor.ID

	// v1 does not require display_name
	_, err = schemas.Upsert(ctx, sqlc.UpsertProfileSchemaParams{
		Scope:     models.ProfileSchemaScopeActor,
		ProjectID: nil,
		Schema:    json.RawMessage(`{"type":"object","properties":{"full_name":{"type":"string"}},"additionalProperties":false}`),
		Active:    true,
	})
	if err != nil {
		t.Fatalf("upsert schema v1: %v", err)
	}
	// user saved a profile without display_name
	_, err = ops.UpsertPlatformProfile(testIdentityFor(actorID), testseed.Caller(testIdentityFor(actorID)), models.UpsertProfileInput{
		ActorID: actorID,
		Profile: json.RawMessage(`{"full_name":"Jane"}`),
	})
	if err != nil {
		t.Fatalf("UpsertPlatformProfile: %v", err)
	}
	// v2 adds display_name as required
	_, err = schemas.Upsert(ctx, sqlc.UpsertProfileSchemaParams{
		Scope:     models.ProfileSchemaScopeActor,
		ProjectID: nil,
		Schema:    json.RawMessage(`{"type":"object","required":["display_name"],"properties":{"full_name":{"type":"string"},"display_name":{"type":"string"}},"additionalProperties":false}`),
		Active:    true,
	})
	if err != nil {
		t.Fatalf("upsert schema v2: %v", err)
	}

	got, err := ops.GetPlatformProfile(testIdentityFor(actorID), actorID)
	if err != nil {
		t.Fatalf("GetPlatformProfile: %v", err)
	}
	if got.SchemaVersion != 1 || !got.Outdated {
		t.Fatalf("want flagged v1 profile (version=1 outdated=true) for missing required field, got %+v", got)
	}
	// document must NOT have been rewritten
	var doc map[string]any
	err = json.Unmarshal(got.Profile, &doc)
	if err != nil {
		t.Fatalf("unmarshal flagged profile: %v", err)
	}
	if len(doc) != 1 || doc["full_name"] != "Jane" {
		t.Fatalf("flagged profile document must stay untouched, got %s", got.Profile)
	}
}

// TestUpsertProfilePfpUrlRoundTrips pins pfp_url as a first-class column:
// the upsert writes it and the read returns it, independent of the profile
// JSONB blob (which is untouched — no schema involvement).
func TestUpsertProfilePfpUrlRoundTrips(t *testing.T) {
	w := testseed.New(t)

	ctx := context.Background()
	ops, _ := testOps(w)

	email := new("jane@trieoh.com")
	actor, err := w.DB.RegisterActor(ctx, sqlc.RegisterActorParams{
		ProjectID:  nil,
		AuthMethod: "password",
		Email:      email,
		Type:       models.HumanActorType,
	})
	if err != nil {
		t.Fatalf("RegisterActor: %v", err)
	}

	pfp := "https://cdn.univents.com.br/jane/pfp.png"
	handle := "jane"
	upserted, err := ops.UpsertPlatformProfile(testIdentityFor(actor.ID), testseed.Caller(testIdentityFor(actor.ID)), models.UpsertProfileInput{
		ActorID: actor.ID,
		Handle:  (*models.Handle)(&handle),
		PfpURL:  (*values.Image)(&pfp),
		// no active schema: the blob is stored unvalidated, untouched by pfp_url
		Profile: json.RawMessage(`{"preferredName":"Jane"}`),
	})
	if err != nil {
		t.Fatalf("UpsertPlatformProfile: %v", err)
	}
	if upserted.PfpURL == nil || *upserted.PfpURL != pfp {
		t.Fatalf("upserted pfp_url = %v, want %s", upserted.PfpURL, pfp)
	}

	got, err := ops.GetPlatformProfile(testIdentityFor(actor.ID), actor.ID)
	if err != nil {
		t.Fatalf("GetPlatformProfile: %v", err)
	}
	if got.PfpURL == nil || *got.PfpURL != pfp {
		t.Fatalf("read pfp_url = %v, want %s", got.PfpURL, pfp)
	}
	if got.Handle == nil || *got.Handle != handle {
		t.Fatalf("read handle = %v, want %s", got.Handle, handle)
	}
	// the JSONB blob is untouched — no pfp_url mirrored into it
	var doc map[string]any
	err = json.Unmarshal(got.Profile, &doc)
	if err != nil {
		t.Fatalf("unmarshal profile blob: %v", err)
	}
	if _, ok := doc["pfp_url"]; ok {
		t.Fatal("pfp_url must not leak into the profile JSONB blob")
	}
}

var (
	schemaV1Full         = fixture("schema_v1_full.json")
	schemaV2New          = fixture("schema_v2_new.json")
	fullyFilledV1Profile = fixture("fully_filled_v1_profile.json")
)

func fixture(name string) string {
	b, err := fs.ReadFile(os.DirFS("testdata"), name)
	if err != nil {
		panic(err)
	}
	return strings.TrimSpace(string(b))
}

func testOps(w *testseed.World) (*profiles.Operations, *profileschemas.Store) {
	schemas := profileschemas.NewStore(w.DB)
	return profiles.New(profiles.Deps{DB: w.DB, Schemas: schemas, Authz: w.Authz}), schemas
}

func testIdentityFor(actorID uuid.UUID) context.Context {
	email := new("jane@trieoh.com")
	return models.WithIdentity(context.Background(), &models.Identity{
		Sub:  models.Subject{ID: actorID, Email: email, Type: models.HumanActorType},
		Cred: models.Credential{Type: models.TokenCredentialType},
	})
}
