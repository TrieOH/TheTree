package profile_schemas

import (
	"IdentityX/internal/authz"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/profileschemas"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"context"
	"uuid"

	"github.com/TrieOH/ts/kit/httpcache"
)

type Deps struct {
	Schemas *profileschemas.Store
	Authz   *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// Reading a schema is public: it shapes public profiles, so anyone may fetch
// it, active or not.

func (o *Operations) GetPlatformProfileSchema(ctx context.Context) (*models.ProjectProfileSchema, error) {
	httpcache.Tag(ctx, cachetags.ProfileSchema(nil))
	return o.Schemas.Get(ctx, models.ProfileSchemaScopeActor, nil)
}

func (o *Operations) GetProjectProfileSchema(ctx context.Context, projectID uuid.UUID) (*models.ProjectProfileSchema, error) {
	httpcache.Tag(ctx, cachetags.ProfileSchema(&projectID))
	return o.Schemas.Get(ctx, models.ProfileSchemaScopeActor, &projectID)
}

func (o *Operations) UpsertPlatformProfileSchema(ctx context.Context, payload models.UpsertProfileSchemaInput) (*models.ProjectProfileSchema, error) {
	err := o.Authz.CheckPlatform(ctx, models.PlatformRoleAdmin)
	if err != nil {
		return nil, err
	}
	payload.ProjectID = nil
	return o.upsert(ctx, payload)
}

func (o *Operations) UpsertProjectProfileSchema(ctx context.Context, payload models.UpsertProfileSchemaInput) (*models.ProjectProfileSchema, error) {
	err := o.Authz.CheckProject(ctx, *payload.ProjectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.upsert(ctx, payload)
}

// upsert purges every profile in the scope too: they migrate to the active
// schema when they're read.
func (o *Operations) upsert(ctx context.Context, payload models.UpsertProfileSchemaInput) (*models.ProjectProfileSchema, error) {
	schema, err := o.Schemas.Upsert(ctx, sqlc.UpsertProfileSchemaParams{
		Scope:     models.ProfileSchemaScopeActor,
		ProjectID: payload.ProjectID,
		Schema:    payload.Schema,
		Active:    payload.Active,
	})
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.ProfileSchema(payload.ProjectID), cachetags.Profiles(payload.ProjectID), cachetags.ProfilesByHandle)
	return schema, nil
}
