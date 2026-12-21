package profiles

import (
	"IdentityX/internal/cachetags"
	"IdentityX/models"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/TrieOH/ts/kit/httpcache"
)

//go:embed platform_profile.schema.json
var embeddedPlatformProfileSchema []byte

// EmbeddedPlatformProfileSchema returns the embedded platform actor profile
// JSON Schema document.
func EmbeddedPlatformProfileSchema() json.RawMessage {
	return json.RawMessage(embeddedPlatformProfileSchema)
}

// SyncPlatformProfileSchema upserts the embedded platform actor profile schema
// on startup (idempotently) and migrates any platform actor profiles whose
// schema_version is behind the active schema version.
func (o *Operations) SyncPlatformProfileSchema(ctx context.Context) error {
	return o.SyncPlatformProfileSchemaWith(ctx, EmbeddedPlatformProfileSchema())
}

// SyncPlatformProfileSchemaWith is the parameterized form of
// SyncPlatformProfileSchema, allowing tests to exercise schema version bumps.
func (o *Operations) SyncPlatformProfileSchemaWith(ctx context.Context, rawSchema json.RawMessage) error {
	active, err := o.Audit.UpsertProfileSchema(ctx, o.Schemas, models.ProjectProfileSchema{
		Scope:     models.ProfileSchemaScopeActor,
		ProjectID: nil,
		Schema:    rawSchema,
		Active:    true,
	})
	if err != nil {
		return fmt.Errorf("upsert platform actor profile schema: %w", err)
	}

	behind, err := o.Profiles.ListPlatformProfilesBehindVersion(ctx, active.Version)
	if err != nil {
		return fmt.Errorf("list platform actor profiles behind version %d: %w", active.Version, err)
	}
	if len(behind) == 0 {
		return nil
	}

	purgeTags := make([]string, 0, len(behind)+3)
	for i := range behind {
		_, err := o.migrateActorProfile(ctx, &behind[i], active)
		if err != nil {
			return fmt.Errorf("migrate platform actor profile %s: %w", behind[i].ActorID, err)
		}
		purgeTags = append(purgeTags, cachetags.Profile(behind[i].ActorID))
	}
	purgeTags = append(purgeTags, cachetags.ProfileSchema(nil), cachetags.Profiles(nil), cachetags.ProfilesByHandle)
	httpcache.Purge(ctx, purgeTags...)
	return nil
}
