package ports

import (
	"IdentityX/models"
	"context"
	"uuid"
)

// ProfileRepo handles actor and organization profile CRUD. The profile is a
// JSONB document validated against a JSON Schema. Each profile carries the
// schema version it was validated against plus an outdated flag.
type ProfileRepo interface {
	Get(ctx context.Context, actorID uuid.UUID) (*models.ActorProfile, error)
	// GetPlatform returns a platform-scoped actor's profile if visible to caller
	// in a single SQL statement.
	GetPlatform(ctx context.Context, actorID uuid.UUID, caller models.ProfileCaller) (*models.ActorProfile, error)
	// GetProject returns a project-scoped actor's profile if visible to caller
	// in a single SQL statement.
	GetProject(ctx context.Context, projectID, actorID uuid.UUID, caller models.ProfileCaller) (*models.ActorProfile, error)
	// GetByHandle resolves a profile by handle across actors and organizations,
	// applying the optional organization filter and caller visibility check in
	// a single SQL statement.
	GetByHandle(ctx context.Context, handle string, organization *bool, caller models.ProfileCaller) (*models.HandleProfile, error)
	// ListPublicOrgProjectsByHandle returns an organization's public project
	// DTOs when the handle resolves to a non-deleted organization visible to
	// callerID (public or member).
	ListPublicOrgProjectsByHandle(ctx context.Context, handle string, callerID *uuid.UUID) (*models.PublicOrgProjects, error)
	// ListProjectsShownByHandle returns the personal projects a person shows
	// on their profile, when the handle is a person's and the profile is
	// public or callerID's own.
	ListProjectsShownByHandle(ctx context.Context, handle string, callerID *uuid.UUID) (*models.ProfileProjects, error)
	// HandleExists reports whether any profile currently claims handle.
	HandleExists(ctx context.Context, handle string) (bool, error)
	Upsert(ctx context.Context, profile models.ActorProfile) (*models.ActorProfile, error)
	// SetMigrationState bumps the schema version pointer or toggles the
	// outdated flag without touching the profile document itself.
	SetMigrationState(ctx context.Context, actorID uuid.UUID, schemaVersion int, outdated bool) (*models.ActorProfile, error)
	// ListOutdated returns profiles flagged as outdated. A nil projectID
	// means the platform scope (actors with no project).
	ListOutdated(ctx context.Context, projectID *uuid.UUID) ([]models.ActorProfile, error)
	// ListByActorIDs returns existing profiles belonging to the given project
	// visible to caller for any of actorIDs. Missing, unauthorized private, and
	// out-of-project profiles are omitted.
	ListByActorIDs(ctx context.Context, projectID uuid.UUID, actorIDs []uuid.UUID, caller models.ProfileCaller) ([]models.ActorProfile, error)
	// ListPlatformByActorIDs returns existing platform-scoped profiles visible
	// to caller for any of actorIDs. Missing, unauthorized private, and
	// project-scoped profiles are omitted.
	ListPlatformByActorIDs(ctx context.Context, actorIDs []uuid.UUID, caller models.ProfileCaller) ([]models.ActorProfile, error)

	// Organization profile operations.
	GetOrgProfile(ctx context.Context, orgID uuid.UUID) (*models.OrganizationProfile, error)
	UpdateOrgProfile(ctx context.Context, profile models.OrganizationProfile) (*models.OrganizationProfile, error)
	SetOrgMigrationState(ctx context.Context, orgID uuid.UUID, schemaVersion int, outdated bool) (*models.OrganizationProfile, error)
	ListOrgProfilesBehindVersion(ctx context.Context, version int) ([]models.OrganizationProfile, error)
	ListPlatformProfilesBehindVersion(ctx context.Context, version int) ([]models.ActorProfile, error)
}
