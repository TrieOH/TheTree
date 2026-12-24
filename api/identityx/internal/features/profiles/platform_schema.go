package profiles

import (
	"IdentityX/internal/cachetags"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/TrieOH/ts/kit/httpcache"
)

//go:embed platform_profile.schema.json
var embeddedPlatformProfileSchema json.RawMessage

// PlatformSchema is the platform actor profile schema, as startup writes it.
func PlatformSchema() sqlc.UpsertProfileSchemaParams {
	return sqlc.UpsertProfileSchemaParams{Scope: models.ProfileSchemaScopeActor, Schema: embeddedPlatformProfileSchema, Active: true}
}

// MigratePlatformProfiles brings the platform actor profiles behind the active
// schema up to it.
func (o *Operations) MigratePlatformProfiles(ctx context.Context, active *models.ProjectProfileSchema, behind []models.ActorProfile) error {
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
