package profiles

import (
	"IdentityX/internal/cachetags"
	"IdentityX/models"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"lib/jsonschema"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpcache"
)

//go:embed organization_profile.schema.json
var embeddedOrgProfileSchema []byte

// EmbeddedOrganizationProfileSchema returns the embedded organization profile
// JSON Schema document.
func EmbeddedOrganizationProfileSchema() json.RawMessage {
	return json.RawMessage(embeddedOrgProfileSchema)
}

// OrganizationSchema is the row the embedded organization schema is kept in.
func OrganizationSchema() models.ProjectProfileSchema {
	return organizationSchema(EmbeddedOrganizationProfileSchema())
}

func organizationSchema(raw json.RawMessage) models.ProjectProfileSchema {
	return models.ProjectProfileSchema{Scope: models.ProfileSchemaScopeOrganization, Schema: raw, Active: true}
}

// SyncOrganizationSchema upserts the embedded organization profile schema on
// startup (idempotently) and migrates any organization profiles whose
// schema_version is behind the active schema version.
func (o *Operations) SyncOrganizationSchema(ctx context.Context) error {
	return o.SyncOrganizationSchemaWith(ctx, EmbeddedOrganizationProfileSchema())
}

// SyncOrganizationSchemaWith is the parameterized form of
// SyncOrganizationSchema, allowing tests to exercise schema version bumps.
func (o *Operations) SyncOrganizationSchemaWith(ctx context.Context, rawSchema json.RawMessage) error {
	active, err := o.Schemas.Upsert(ctx, organizationSchema(rawSchema))
	if err != nil {
		return fmt.Errorf("upsert organization profile schema: %w", err)
	}

	behind, err := o.Profiles.ListOrgProfilesBehindVersion(ctx, active.Version)
	if err != nil {
		return fmt.Errorf("list organization profiles behind version %d: %w", active.Version, err)
	}
	return o.MigrateOrgProfiles(ctx, active, behind)
}

// MigrateOrgProfiles moves the organization profiles behind the active schema
// to it, and purges their cached reads.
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

func (o *Operations) loadActiveOrgSchema(ctx context.Context) (*models.ProjectProfileSchema, error) {
	s, err := o.Schemas.Get(ctx, models.ProfileSchemaScopeOrganization, nil)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, errNoActiveSchema
		}
		return nil, err
	}
	if !s.Active {
		return nil, errNoActiveSchema
	}
	return s, nil
}

func (o *Operations) migrateOrgOnDemand(ctx context.Context, profile *models.OrganizationProfile) (*models.OrganizationProfile, error) {
	schema, err := o.loadActiveOrgSchema(ctx)
	if err != nil {
		if errors.Is(err, errNoActiveSchema) {
			return profile, nil
		}
		return nil, err
	}
	return o.migrateOrgProfile(ctx, profile, schema)
}

func (o *Operations) migrateOrgProfile(ctx context.Context, profile *models.OrganizationProfile, schema *models.ProjectProfileSchema) (*models.OrganizationProfile, error) {
	if profile.SchemaVersion >= schema.Version {
		return profile, nil
	}

	// fast path: document already validates against the active schema
	err := jsonschema.Validate(schema.Schema, profile.Profile)
	if err == nil {
		return o.Profiles.SetOrgMigrationState(ctx, profile.OrganizationID, schema.Version, false)
	}

	// auto-migrate: drop forbidden fields, re-validate, and persist
	pruned, perr := pruneToSchema(schema.Schema, profile.Profile)
	if perr == nil {
		verr := jsonschema.Validate(schema.Schema, pruned)
		if verr == nil {
			return o.Profiles.UpdateOrgProfile(ctx, models.OrganizationProfile{
				OrganizationID: profile.OrganizationID,
				Profile:        pruned,
				SchemaVersion:  schema.Version,
				Outdated:       false,
			})
		}
	}

	// cannot auto-migrate: keep version and flag outdated
	if profile.Outdated {
		return profile, nil
	}
	return o.Profiles.SetOrgMigrationState(ctx, profile.OrganizationID, profile.SchemaVersion, true)
}
