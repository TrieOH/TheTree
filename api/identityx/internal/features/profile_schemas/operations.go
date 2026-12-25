package profile_schemas

import (
	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/authz"
	"IdentityX/internal/profileschemas"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"context"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

type Deps struct {
	Schemas *profileschemas.Store
	Authz   *authz.Service
	Audit   *audit.Log
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// Reading a schema is public: it shapes public profiles, so anyone may fetch
// it, active or not.

func (o *Operations) GetPlatformProfileSchema(ctx context.Context) (*models.ProjectProfileSchema, error) {
	return o.get(ctx, nil)
}

func (o *Operations) GetProjectProfileSchema(ctx context.Context, projectID uuid.UUID) (*models.ProjectProfileSchema, error) {
	return o.get(ctx, &projectID)
}

func (o *Operations) get(ctx context.Context, projectID *uuid.UUID) (*models.ProjectProfileSchema, error) {
	schema, err := o.Schemas.Get(ctx, models.ProfileSchemaScopeActor, projectID)
	if err == nil && schema == nil {
		return nil, &database.NotFoundError{Named: errs.ErrProfileSchemaNotFound}
	}
	return schema, err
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

func (o *Operations) upsert(ctx context.Context, payload models.UpsertProfileSchemaInput) (*models.ProjectProfileSchema, error) {
	old, err := o.Schemas.Get(ctx, models.ProfileSchemaScopeActor, payload.ProjectID)
	if err != nil {
		return nil, err
	}
	schema, err := o.Schemas.Upsert(ctx, sqlc.UpsertProfileSchemaParams{
		Scope:     models.ProfileSchemaScopeActor,
		ProjectID: payload.ProjectID,
		Schema:    payload.Schema,
		Active:    payload.Active,
	})
	if err != nil {
		return nil, err
	}
	audit.ProfileSchemaSet(ctx, o.Audit, old, schema)
	return schema, nil
}
