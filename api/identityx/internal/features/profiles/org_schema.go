package profiles

import (
	"IdentityX/internal/cachetags"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"lib/jsonschema"

	"github.com/TrieOH/ts/kit/httpcache"
)

//go:embed organization_profile.schema.json
var embeddedOrgProfileSchema json.RawMessage

// OrganizationSchema is the organization profile schema, as startup writes it.
func OrganizationSchema() sqlc.UpsertProfileSchemaParams {
	return sqlc.UpsertProfileSchemaParams{Scope: models.ProfileSchemaScopeOrganization, Schema: embeddedOrgProfileSchema, Active: true}
}

// MigrateOrgProfiles brings the profiles behind the active schema up to it.
func (o *Operations) MigrateOrgProfiles(ctx context.Context, active *models.ProjectProfileSchema, behind []models.OrganizationProfile) error {
	if len(behind) == 0 {
		return nil
	}

	purgeTags := make([]string, 0, len(behind)+1)
	for i := range behind {
		_, err := o.migrateOrgProfile(ctx, &behind[i], active)
		if err != nil {
			return fmt.Errorf("migrate organization profile %s: %w", behind[i].OrganizationID, err)
		}
		purgeTags = append(purgeTags, cachetags.Org(behind[i].OrganizationID))
	}
	purgeTags = append(purgeTags, cachetags.ProfilesByHandle)
	httpcache.Purge(ctx, purgeTags...)
	return nil
}

func (o *Operations) migrateOrgOnDemand(ctx context.Context, profile *models.OrganizationProfile) (*models.OrganizationProfile, error) {
	schema, err := o.loadActiveSchema(ctx, models.ProfileSchemaScopeOrganization, nil)
	if errors.Is(err, errNoActiveSchema) {
		return profile, nil
	}
	if err != nil {
		return nil, err
	}
	return o.migrateOrgProfile(ctx, profile, schema)
}

func (o *Operations) migrateOrgProfile(ctx context.Context, profile *models.OrganizationProfile, schema *models.ProjectProfileSchema) (*models.OrganizationProfile, error) {
	if profile.SchemaVersion >= schema.Version {
		return profile, nil
	}

	err := jsonschema.Validate(schema.Schema, profile.Profile)
	if err == nil {
		return o.DB.SetOrganizationProfileMigrationState(ctx, sqlc.SetOrganizationProfileMigrationStateParams{
			OrganizationID: &profile.OrganizationID,
			SchemaVersion:  schema.Version,
			Outdated:       false,
		})
	}

	pruned, perr := pruneToSchema(schema.Schema, profile.Profile)
	if perr == nil {
		verr := jsonschema.Validate(schema.Schema, pruned)
		if verr == nil {
			return o.DB.UpdateOrganizationProfile(ctx, sqlc.UpdateOrganizationProfileParams{
				OrganizationID: &profile.OrganizationID,
				Profile:        pruned,
				SchemaVersion:  schema.Version,
				Outdated:       false,
			})
		}
	}

	if profile.Outdated {
		return profile, nil
	}
	return o.DB.SetOrganizationProfileMigrationState(ctx, sqlc.SetOrganizationProfileMigrationStateParams{
		OrganizationID: &profile.OrganizationID,
		SchemaVersion:  profile.SchemaVersion,
		Outdated:       true,
	})
}
