package profile_schemas

import (
	"IdentityX/internal/authz"
	"IdentityX/internal/cachetags"
	"IdentityX/models"
	"IdentityX/ports"
	"context"
	"uuid"

	"github.com/TrieOH/ts/kit/httpcache"
)

type Deps struct {
	Schemas  ports.ProfileSchemaRepo
	Projects ports.ProjectRepo
	Authz    *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// GetSchema returns the actor profile schema (active or inactive) for the
// scope. Public read: schemas shape public profiles, so anyone may fetch them.
func (o *Operations) GetSchema(ctx context.Context, projectID *uuid.UUID) (*models.ProjectProfileSchema, error) {
	return o.Schemas.Get(ctx, models.ProfileSchemaScopeActor, projectID)
}

func (o *Operations) UpsertSchema(ctx context.Context, payload models.UpsertProfileSchemaInput) (*models.ProjectProfileSchema, error) {
	if payload.ProjectID == nil {
		err := o.Authz.CheckPlatform(ctx, models.PlatformRoleAdmin)
		if err != nil {
			return nil, err
		}
		return o.Schemas.Upsert(ctx, models.ProjectProfileSchema{
			Scope:     models.ProfileSchemaScopeActor,
			ProjectID: nil,
			Schema:    payload.Schema,
			Active:    payload.Active,
		})
	}

	err := o.Authz.CheckProject(ctx, *payload.ProjectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}

	return o.Schemas.Upsert(ctx, models.ProjectProfileSchema{
		Scope:     models.ProfileSchemaScopeActor,
		ProjectID: payload.ProjectID,
		Schema:    payload.Schema,
		Active:    payload.Active,
	})
}

func (o *Operations) GetPlatformProfileSchema(ctx context.Context) (*models.ProjectProfileSchema, error) {
	schema, err := o.GetSchema(ctx, nil)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.ProfileSchema(nil))
	return schema, nil
}

func (o *Operations) GetProjectProfileSchema(ctx context.Context, projectID uuid.UUID) (*models.ProjectProfileSchema, error) {
	schema, err := o.GetSchema(ctx, &projectID)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.ProfileSchema(&projectID))
	return schema, nil
}

func (o *Operations) UpsertPlatformProfileSchema(ctx context.Context, payload models.UpsertProfileSchemaInput) (*models.ProjectProfileSchema, error) {
	payload.ProjectID = nil
	schema, err := o.UpsertSchema(ctx, payload)
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.ProfileSchema(nil), cachetags.Profiles(nil), cachetags.ProfilesByHandle)
	return schema, nil
}

func (o *Operations) UpsertProjectProfileSchema(ctx context.Context, payload models.UpsertProfileSchemaInput) (*models.ProjectProfileSchema, error) {
	schema, err := o.UpsertSchema(ctx, payload)
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.ProfileSchema(payload.ProjectID), cachetags.Profiles(payload.ProjectID), cachetags.ProfilesByHandle)
	return schema, nil
}
