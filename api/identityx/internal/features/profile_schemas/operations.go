// Package profile_schemas is the profile schemas feature: its repo, handlers
// and operations. Build wires it.
package profile_schemas

import (
	"IdentityX/internal/audit"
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
	Audit    *audit.Log
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// GetSchema returns the active profile schema for the scope. Public read:
// schemas shape public profiles, so anyone may fetch them.
func (o *Operations) GetSchema(ctx context.Context, projectID *uuid.UUID) (*models.ProjectProfileSchema, error) {
	return o.Schemas.Get(ctx, models.ProfileSchemaScopeActor, projectID)
}

func (o *Operations) UpsertSchema(ctx context.Context, payload models.UpsertProfileSchemaInput) (*models.ProjectProfileSchema, error) {
	// Platform schema: a platform-scoped write, so it is gated on the
	// caller's platform role rather than a project membership.
	if payload.ProjectID == nil {
		err := o.Authz.CheckPlatform(ctx, models.PlatformRoleAdmin)
		if err != nil {
			return nil, err
		}
		return o.Audit.UpsertProfileSchema(ctx, o.Schemas, models.ProjectProfileSchema{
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

	return o.Audit.UpsertProfileSchema(ctx, o.Schemas, models.ProjectProfileSchema{
		Scope:     models.ProfileSchemaScopeActor,
		ProjectID: payload.ProjectID,
		Schema:    payload.Schema,
		Active:    payload.Active,
	})
}

// GetPlatformProfileSchema reads the platform's profile schema.
func (o *Operations) GetPlatformProfileSchema(ctx context.Context) (*models.ProjectProfileSchema, error) {
	schema, err := o.GetSchema(ctx, nil)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.ProfileSchema(nil))
	return schema, nil
}

// GetProjectProfileSchema reads a project's profile schema.
func (o *Operations) GetProjectProfileSchema(ctx context.Context, projectID uuid.UUID) (*models.ProjectProfileSchema, error) {
	schema, err := o.GetSchema(ctx, &projectID)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.ProfileSchema(&projectID))
	return schema, nil
}

// UpsertPlatformProfileSchema writes the platform's profile schema and
// purges the platform schema and platform profiles' cached reads.
func (o *Operations) UpsertPlatformProfileSchema(ctx context.Context, payload models.UpsertProfileSchemaInput) (*models.ProjectProfileSchema, error) {
	payload.ProjectID = nil
	schema, err := o.UpsertSchema(ctx, payload)
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.ProfileSchema(nil), cachetags.Profiles(nil), cachetags.ProfilesByHandle)
	return schema, nil
}

// UpsertProjectProfileSchema writes a project's profile schema and purges
// that project's cached schema and profile reads.
func (o *Operations) UpsertProjectProfileSchema(ctx context.Context, payload models.UpsertProfileSchemaInput) (*models.ProjectProfileSchema, error) {
	schema, err := o.UpsertSchema(ctx, payload)
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.ProfileSchema(payload.ProjectID), cachetags.Profiles(payload.ProjectID), cachetags.ProfilesByHandle)
	return schema, nil
}
