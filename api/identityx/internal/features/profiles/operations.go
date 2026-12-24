package profiles

import (
	"IdentityX/errs"
	"IdentityX/internal/authz"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/handles"
	"IdentityX/internal/profileschemas"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"lib/jsonschema"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/xslices"
)

type Deps struct {
	DB      *sqlc.DB
	Schemas *profileschemas.Store
	Authz   *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// callerFromContext is who is looking: these reads are public, and show
// private profiles to whoever may see them.
func callerFromContext(ctx context.Context) models.ProfileCaller {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return models.ProfileCaller{}
	}
	return models.ProfileCaller{ID: &ident.Sub.ID, ProjectID: ident.Sub.ProjectID, Type: &ident.Sub.Type}
}

// tag lets the edge keep a public profile, and nobody a private one.
func tag(ctx context.Context, visibility models.ProfileVisibility, tags ...string) {
	if visibility == models.ProfileVisibilityPublic {
		httpcache.Tag(ctx, tags...)
	} else {
		cachetags.NoStore(ctx)
	}
}

func validateVisibility(v models.ProfileVisibility) error {
	if v != models.ProfileVisibilityPublic && v != models.ProfileVisibilityPrivate {
		return errs.ErrInvalidProfileVisibility
	}
	return nil
}

// GetProfileByHandle resolves a profile by handle across actors and
// organizations. When organization is nil, whichever kind owns the handle is
// returned; when true, only organizations match; when false, only actors match.
// Private profiles are only visible to authorized callers (others receive 404)
// and are never edge-cached.
func (o *Operations) GetProfileByHandle(ctx context.Context, handle string, organization *bool) (*models.HandleProfile, error) {
	caller := callerFromContext(ctx)
	hp, err := o.DB.GetProfileByHandle(ctx, sqlc.GetProfileByHandleParams{
		Handle:          &handle,
		Organization:    organization,
		CallerID:        caller.ID,
		CallerProjectID: caller.ProjectID,
		CallerType:      (*string)(caller.Type),
	})
	if err != nil {
		return nil, err
	}

	if hp.Kind == models.ProfileKindOrganization {
		migrated, err := o.migrateOrgOnDemand(ctx, &models.OrganizationProfile{
			OrganizationID: *hp.OrganizationID,
			Handle:         hp.Handle,
			PfpURL:         hp.PfpURL,
			Visibility:     hp.Visibility,
			Profile:        hp.Profile,
			SchemaVersion:  hp.SchemaVersion,
			Outdated:       hp.Outdated,
			UpdatedAt:      hp.UpdatedAt,
		})
		if err != nil {
			return nil, err
		}
		hp.Profile, hp.SchemaVersion, hp.Outdated, hp.UpdatedAt = migrated.Profile, migrated.SchemaVersion, migrated.Outdated, migrated.UpdatedAt
		tag(ctx, hp.Visibility, cachetags.Org(*hp.OrganizationID), cachetags.ProfilesByHandle)
		return hp, nil
	}

	// Actor profile: migrate against the actor's scope (project or platform).
	migrated, err := o.migrateOnDemand(ctx, &models.ActorProfile{
		ActorID:       *hp.ActorID,
		Handle:        hp.Handle,
		PfpURL:        hp.PfpURL,
		Visibility:    hp.Visibility,
		Profile:       hp.Profile,
		SchemaVersion: hp.SchemaVersion,
		Outdated:      hp.Outdated,
		UpdatedAt:     hp.UpdatedAt,
	}, hp.ActorProjectID)
	if err != nil {
		return nil, err
	}
	hp.Profile, hp.SchemaVersion, hp.Outdated, hp.UpdatedAt = migrated.Profile, migrated.SchemaVersion, migrated.Outdated, migrated.UpdatedAt
	tag(ctx, hp.Visibility, cachetags.Profile(*hp.ActorID), cachetags.ProfilesByHandle)
	return hp, nil
}

// ListPublicOrgProjects returns the projects on the profile a handle names:
// an organization's, or the ones a person chose to show. Private
// organizations are only visible to their members and private profiles to
// their owner; anyone else receives 404, and neither is edge-cached.
func (o *Operations) ListPublicOrgProjects(ctx context.Context, handle string) ([]models.PublicProject, error) {
	callerID := callerFromContext(ctx).ID
	rows, err := o.DB.ListPublicOrgProjectsByHandle(ctx, sqlc.ListPublicOrgProjectsByHandleParams{Handle: &handle, CallerID: callerID})
	if err != nil {
		return nil, err
	}
	// One row even for an organization with no projects, its project null.
	if len(rows) == 0 {
		return o.listShownProjects(ctx, handle, callerID)
	}
	projects := make([]models.PublicProject, 0, len(rows))
	for _, r := range rows {
		projects = appendPublicProject(projects, r.ProjectID, r.ProjectName, r.ProjectBrandSlug, r.ProjectLogoUrl, r.ProjectCreatedAt)
	}
	tag(ctx, rows[0].OrganizationVisibility, cachetags.Org(rows[0].OrganizationID), cachetags.ProfilesByHandle)
	return projects, nil
}

// listShownProjects is ListPublicOrgProjects for a person's profile.
func (o *Operations) listShownProjects(ctx context.Context, handle string, callerID *uuid.UUID) ([]models.PublicProject, error) {
	rows, err := o.DB.ListProjectsShownByHandle(ctx, sqlc.ListProjectsShownByHandleParams{Handle: &handle, CallerID: callerID})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, &database.NotFoundError{Named: errs.ErrProfileNotFound}
	}
	projects := make([]models.PublicProject, 0, len(rows))
	for _, r := range rows {
		projects = appendPublicProject(projects, r.ProjectID, r.ProjectName, r.ProjectBrandSlug, r.ProjectLogoUrl, r.ProjectCreatedAt)
	}
	tag(ctx, rows[0].ProfileVisibility, cachetags.Profile(rows[0].ActorID), cachetags.ProfilesByHandle)
	return projects, nil
}

// appendPublicProject adds the project of a joined row. A profile without
// projects is one row with none.
func appendPublicProject(items []models.PublicProject, id *uuid.UUID, name, brandSlug, logoURL *string, createdAt *time.Time) []models.PublicProject {
	if id == nil {
		return items
	}
	return append(items, models.PublicProject{ID: *id, Name: *name, BrandSlug: *brandSlug, LogoURL: logoURL, CreatedAt: *createdAt})
}

// CheckHandleAvailability reports whether handle is valid, not reserved, and
// not currently claimed by any profile (public or private).
func (o *Operations) CheckHandleAvailability(ctx context.Context, handle string) (*models.HandleAvailability, error) {
	if !handles.IsValid(handle) {
		return &models.HandleAvailability{Available: false}, nil
	}
	exists, err := o.DB.HandleExists(ctx, &handle)
	if err != nil {
		return nil, err
	}
	return &models.HandleAvailability{Available: !exists}, nil
}

// GetPlatformProfile returns a platform-scoped actor's profile (project_id is
// NULL) if visible to the caller. Missing, project-scoped, and unauthorized
// private profiles all take the same single-query path and return 404.
func (o *Operations) GetPlatformProfile(ctx context.Context, actorID uuid.UUID) (*models.ActorProfile, error) {
	profile, err := o.DB.GetVisiblePlatformProfile(ctx, sqlc.GetVisiblePlatformProfileParams{ActorID: &actorID, CallerID: callerFromContext(ctx).ID})
	if err != nil {
		return nil, err
	}
	migrated, err := o.migrateOnDemand(ctx, profile, nil)
	if err != nil {
		return nil, err
	}
	tag(ctx, migrated.Visibility, cachetags.Profile(actorID), cachetags.Profiles(nil))
	return migrated, nil
}

// GetProjectProfile returns a project-scoped actor's profile if visible to the
// caller. Missing, out-of-project, and unauthorized private profiles all take
// the same single-query path and return 404.
func (o *Operations) GetProjectProfile(ctx context.Context, actorID, projectID uuid.UUID) (*models.ActorProfile, error) {
	caller := callerFromContext(ctx)
	profile, err := o.DB.GetVisibleProjectProfile(ctx, sqlc.GetVisibleProjectProfileParams{
		ActorID:         &actorID,
		ProjectID:       &projectID,
		CallerID:        caller.ID,
		CallerProjectID: caller.ProjectID,
		CallerType:      (*string)(caller.Type),
	})
	if err != nil {
		return nil, err
	}
	migrated, err := o.migrateOnDemand(ctx, profile, &projectID)
	if err != nil {
		return nil, err
	}
	tag(ctx, migrated.Visibility, cachetags.Profile(actorID), cachetags.Profiles(&projectID))
	return migrated, nil
}

// errNoActiveSchema marks a scope without a schema (none configured or
// inactive). Profiles in that scope are stored unvalidated and have no
// version to migrate to.
var errNoActiveSchema = errors.New("no active profile schema")

// loadActiveSchema returns the active schema for the scope, or
// errNoActiveSchema when no schema exists or the existing one is inactive.
func (o *Operations) loadActiveSchema(ctx context.Context, scope models.ProfileSchemaScope, projectID *uuid.UUID) (*models.ProjectProfileSchema, error) {
	s, err := o.Schemas.Get(ctx, scope, projectID)
	if errors.Is(err, database.ErrNotFound) || err == nil && !s.Active {
		return nil, errNoActiveSchema
	}
	return s, err
}

// validateAndStamp validates the profile against the active schema and
// returns the schema version to stamp on it (1 when no schema applies, so
// the profile is stored unvalidated). A failed validation is a client error.
func validateAndStamp(schema *models.ProjectProfileSchema, profile json.RawMessage) (int, error) {
	if schema == nil {
		return 1, nil
	}
	err := jsonschema.Validate(schema.Schema, profile)
	if err != nil {
		return 0, &errs.ProfileSchemaViolationError{Err: err}
	}
	return schema.Version, nil
}

// migrateOnDemand moves a profile to the active schema version when the
// read path finds it behind. Documents that already validate bump the
// version pointer. Documents that only carry fields the new schema forbids
// (additionalProperties: false) are auto-migrated on read: the forbidden
// fields are dropped, the pruned document is persisted at the new version.
// Only when the pruned document still does not validate — e.g. the new
// schema requires a field the old document cannot provide — does the
// profile keep its version and get flagged outdated for admin resolution.
// The write is skipped when the migration state would not change, so reads
// stay stable.
func (o *Operations) migrateOnDemand(ctx context.Context, profile *models.ActorProfile, projectID *uuid.UUID) (*models.ActorProfile, error) {
	schema, err := o.loadActiveSchema(ctx, models.ProfileSchemaScopeActor, projectID)
	if errors.Is(err, errNoActiveSchema) {
		return profile, nil
	}
	if err != nil {
		return nil, err
	}
	return o.migrateActorProfile(ctx, profile, schema)
}

func (o *Operations) migrateActorProfile(ctx context.Context, profile *models.ActorProfile, schema *models.ProjectProfileSchema) (*models.ActorProfile, error) {
	if profile.SchemaVersion >= schema.Version {
		return profile, nil
	}

	err := jsonschema.Validate(schema.Schema, profile.Profile)
	if err == nil {
		return o.DB.SetActorProfileMigrationState(ctx, sqlc.SetActorProfileMigrationStateParams{
			ActorID:       &profile.ActorID,
			SchemaVersion: schema.Version,
			Outdated:      false,
		})
	}

	pruned, perr := pruneToSchema(schema.Schema, profile.Profile)
	if perr == nil {
		err := jsonschema.Validate(schema.Schema, pruned)
		if err == nil {
			return o.DB.UpsertActorProfile(ctx, sqlc.UpsertActorProfileParams{
				ActorID:       &profile.ActorID,
				Handle:        profile.Handle,
				PfpUrl:        profile.PfpURL,
				Visibility:    (*string)(&profile.Visibility),
				Profile:       pruned,
				SchemaVersion: schema.Version,
			})
		}
	}

	if profile.Outdated {
		return profile, nil
	}
	return o.DB.SetActorProfileMigrationState(ctx, sqlc.SetActorProfileMigrationStateParams{
		ActorID:       &profile.ActorID,
		SchemaVersion: profile.SchemaVersion,
		Outdated:      true,
	})
}

// pruneToSchema rewrites a profile document to satisfy the given schema by
// dropping every property the schema forbids: keys not listed under
// "properties" are removed wherever "additionalProperties" is false, and
// nested objects are pruned recursively. Fields the schema still allows are
// left untouched. The result is only meaningful if it re-validates against
// the schema; callers must re-run jsonschema.Validate.
func pruneToSchema(schema, doc json.RawMessage) (json.RawMessage, error) {
	var sch map[string]any
	err := json.Unmarshal(schema, &sch)
	if err != nil {
		return nil, fmt.Errorf("prune: invalid schema json: %w", err)
	}
	var inst any
	err = json.Unmarshal(doc, &inst)
	if err != nil {
		return nil, fmt.Errorf("prune: invalid instance json: %w", err)
	}
	pruned, err := pruneNode(sch, inst)
	if err != nil {
		return nil, err
	}
	out, err := json.Marshal(pruned)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// pruneNode drops keys from an instance object that its schema node
// forbids, recursing into nested objects and array items. It understands
// the JSON Schema draft 2020-12 shape: {"type": ..., "properties": {...},
// "additionalProperties": bool, "items": {...}}. Nodes without a
// "properties" map are returned untouched.
func pruneNode(sch, inst any) (any, error) {
	schemaNode, _ := sch.(map[string]any)
	obj, ok := inst.(map[string]any)
	if !ok {
		if arr, isArr := inst.([]any); isArr {
			items, _ := schemaNode["items"].(map[string]any)
			for i, el := range arr {
				pruned, err := pruneNode(items, el)
				if err != nil {
					return nil, err
				}
				arr[i] = pruned
			}
			return arr, nil
		}
		return inst, nil
	}

	props, _ := schemaNode["properties"].(map[string]any)
	if props == nil {
		return inst, nil
	}
	strict := false
	if ap, ok := schemaNode["additionalProperties"].(bool); ok && !ap {
		strict = true
	}

	out := make(map[string]any, len(obj))
	for key, val := range obj {
		sub, ok := props[key]
		if !ok {
			if strict {
				continue // drop the forbidden key
			}
			out[key] = val
			continue
		}
		pruned, err := pruneNode(sub, val)
		if err != nil {
			return nil, err
		}
		out[key] = pruned
	}
	return out, nil
}

// UpsertPlatformProfile upserts the caller's profile against the platform
// schema; only the actor themselves can edit.
func (o *Operations) UpsertPlatformProfile(ctx context.Context, caller *models.Identity, payload models.UpsertProfileInput) (*models.ActorProfile, error) {
	if caller.Sub.ID != payload.ActorID {
		return nil, errs.ErrNotProfileOwner
	}
	return o.upsert(ctx, payload, nil)
}

// UpsertProjectProfile upserts an actor's profile against the project's
// schema, for the actor themselves or an admin of the project.
func (o *Operations) UpsertProjectProfile(ctx context.Context, caller *models.Identity, payload models.UpsertProfileInput, projectID uuid.UUID) (*models.ActorProfile, error) {
	if caller.Sub.ID != payload.ActorID {
		err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
		if err != nil {
			return nil, err
		}
	}
	// Platform actors have no project, and are never reachable through
	// project routes.
	actor, err := o.DB.GetActorByID(ctx, payload.ActorID)
	if err != nil {
		return nil, err
	}
	if actor.ProjectID == nil || *actor.ProjectID != projectID {
		return nil, errs.ErrActorOutsideProject
	}
	return o.upsert(ctx, payload, &projectID)
}

func (o *Operations) upsert(ctx context.Context, payload models.UpsertProfileInput, projectID *uuid.UUID) (*models.ActorProfile, error) {
	if payload.Handle != nil {
		err := handles.Validate(*payload.Handle)
		if err != nil {
			return nil, err
		}
	}
	if payload.Visibility != nil {
		err := validateVisibility(*payload.Visibility)
		if err != nil {
			return nil, err
		}
	}

	schema, err := o.loadActiveSchema(ctx, models.ProfileSchemaScopeActor, projectID)
	if err != nil && !errors.Is(err, errNoActiveSchema) {
		return nil, err
	}
	version, err := validateAndStamp(schema, payload.Profile)
	if err != nil {
		return nil, err
	}

	profile, err := o.DB.UpsertActorProfile(ctx, sqlc.UpsertActorProfileParams{
		ActorID:       &payload.ActorID,
		Handle:        payload.Handle,
		PfpUrl:        payload.PfpURL,
		Visibility:    (*string)(payload.Visibility),
		Profile:       payload.Profile,
		SchemaVersion: version,
	})
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.Profile(payload.ActorID), cachetags.ProfilesByHandle)
	return profile, nil
}

// maxBatch is how many profiles one batch read answers.
const maxBatch = 200

// BatchGetPlatformProfiles reads up to 200 platform-scoped actor profiles in a
// single query, filtering by caller visibility and migrating each on demand
// against the platform's active schema.
func (o *Operations) BatchGetPlatformProfiles(ctx context.Context, actorIDs []uuid.UUID) ([]models.ActorProfile, error) {
	if len(actorIDs) == 0 {
		return []models.ActorProfile{}, nil
	}
	profiles, err := o.DB.GetPlatformActorProfilesByIDs(ctx, sqlc.GetPlatformActorProfilesByIDsParams{
		ActorIds: xslices.Unique(actorIDs, maxBatch),
		CallerID: callerFromContext(ctx).ID,
	})
	if err != nil {
		return nil, err
	}
	return o.migrateAll(ctx, profiles, nil)
}

// BatchGetProjectProfiles reads up to 200 project-scoped actor profiles in a
// single query, filtering by caller visibility and migrating each on demand
// against the project's active schema.
func (o *Operations) BatchGetProjectProfiles(ctx context.Context, projectID uuid.UUID, actorIDs []uuid.UUID) ([]models.ActorProfile, error) {
	if len(actorIDs) == 0 {
		return []models.ActorProfile{}, nil
	}
	caller := callerFromContext(ctx)
	profiles, err := o.DB.GetProjectActorProfilesByIDs(ctx, sqlc.GetProjectActorProfilesByIDsParams{
		ProjectID:       &projectID,
		ActorIds:        xslices.Unique(actorIDs, maxBatch),
		CallerID:        caller.ID,
		CallerProjectID: caller.ProjectID,
		CallerType:      (*string)(caller.Type),
	})
	if err != nil {
		return nil, err
	}
	return o.migrateAll(ctx, profiles, &projectID)
}

func (o *Operations) migrateAll(ctx context.Context, profiles []models.ActorProfile, projectID *uuid.UUID) ([]models.ActorProfile, error) {
	schema, err := o.loadActiveSchema(ctx, models.ProfileSchemaScopeActor, projectID)
	if errors.Is(err, errNoActiveSchema) {
		return profiles, nil
	}
	if err != nil {
		return nil, err
	}
	for i := range profiles {
		migrated, err := o.migrateActorProfile(ctx, &profiles[i], schema)
		if err != nil {
			return nil, err
		}
		profiles[i] = *migrated
	}
	return profiles, nil
}

// ListOutdatedPlatformProfiles lists the platform's profiles that failed to
// migrate to the active schema version, private ones included.
func (o *Operations) ListOutdatedPlatformProfiles(ctx context.Context) ([]models.ActorProfile, error) {
	err := o.Authz.CheckPlatform(ctx, models.PlatformRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.ListOutdatedProfiles(ctx, nil)
}

func (o *Operations) ListOutdatedProjectProfiles(ctx context.Context, projectID uuid.UUID) ([]models.ActorProfile, error) {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.ListOutdatedProfiles(ctx, &projectID)
}
