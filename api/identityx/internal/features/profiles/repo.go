package profiles

import (
	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"IdentityX/ports"
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.ProfileRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{
		q:   q,
		dbe: database.NewErrorHandler(errs.ErrProfileNotFound),
	}
}

// db is the queries handle, on the context's transaction when it carries one.
func (r *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, r.q) }

func mapActorProfile(src sqlc.Profile) models.ActorProfile {
	var actorID uuid.UUID
	if src.ActorID != nil {
		actorID = *src.ActorID
	}
	return models.ActorProfile{
		ActorID:       actorID,
		Handle:        src.Handle,
		PfpURL:        src.PfpUrl,
		Visibility:    models.ProfileVisibility(src.Visibility),
		Profile:       src.Profile,
		SchemaVersion: src.SchemaVersion,
		Outdated:      src.Outdated,
		UpdatedAt:     src.UpdatedAt,
	}
}

func mapOrgProfile(src sqlc.Profile) models.OrganizationProfile {
	var orgID uuid.UUID
	if src.OrganizationID != nil {
		orgID = *src.OrganizationID
	}
	return models.OrganizationProfile{
		OrganizationID: orgID,
		Handle:         src.Handle,
		PfpURL:         src.PfpUrl,
		Visibility:     models.ProfileVisibility(src.Visibility),
		Profile:        src.Profile,
		SchemaVersion:  src.SchemaVersion,
		Outdated:       src.Outdated,
		UpdatedAt:      src.UpdatedAt,
	}
}

func mapHandleProfile(src sqlc.GetProfileByHandleRow) models.HandleProfile {
	kind := models.ProfileKindActor
	if src.OrganizationID != nil {
		kind = models.ProfileKindOrganization
	}
	return models.HandleProfile{
		Kind:           kind,
		ActorID:        src.ActorID,
		ActorProjectID: src.ActorProjectID,
		OrganizationID: src.OrganizationID,
		Name:           src.OrganizationName,
		Handle:         src.Handle,
		PfpURL:         src.PfpUrl,
		Visibility:     models.ProfileVisibility(src.Visibility),
		Profile:        src.Profile,
		SchemaVersion:  src.SchemaVersion,
		Outdated:       src.Outdated,
		UpdatedAt:      src.UpdatedAt,
	}
}

func callerTypeString(t *models.ActorType) *string {
	if t == nil {
		return nil
	}
	s := string(*t)
	return &s
}

// GetByHandle resolves a profile by handle across actors and organizations,
// applying the optional organization filter and caller visibility check in
// a single SQL statement.
func (r *Repo) GetByHandle(ctx context.Context, handle string, organization *bool, caller models.ProfileCaller) (*models.HandleProfile, error) {
	result, err := r.db(ctx).GetProfileByHandle(ctx, sqlc.GetProfileByHandleParams{
		Handle:          &handle,
		Organization:    organization,
		CallerID:        caller.ID,
		CallerProjectID: caller.ProjectID,
		CallerType:      callerTypeString(caller.Type),
	})
	return database.One(result, err, r.dbe, mapHandleProfile)
}

func (r *Repo) ListPublicOrgProjectsByHandle(ctx context.Context, handle string, callerID *uuid.UUID) (*models.PublicOrgProjects, error) {
	rows, err := r.db(ctx).ListPublicOrgProjectsByHandle(ctx, sqlc.ListPublicOrgProjectsByHandleParams{
		Handle:   &handle,
		CallerID: callerID,
	})
	if err != nil {
		return nil, r.dbe(err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("%w: %w", errs.ErrProfileNotFound, database.ErrNotFound)
	}
	out := &models.PublicOrgProjects{
		OrganizationID: rows[0].OrganizationID,
		Visibility:     models.ProfileVisibility(rows[0].OrganizationVisibility),
		Items:          make([]models.PublicProject, 0, len(rows)),
	}
	for _, row := range rows {
		out.Items = appendPublicProject(out.Items, row.ProjectID, row.ProjectName, row.ProjectBrandSlug, row.ProjectLogoUrl, row.ProjectCreatedAt)
	}
	return out, nil
}

func (r *Repo) ListProjectsShownByHandle(ctx context.Context, handle string, callerID *uuid.UUID) (*models.ProfileProjects, error) {
	rows, err := r.db(ctx).ListProjectsShownByHandle(ctx, sqlc.ListProjectsShownByHandleParams{Handle: &handle, CallerID: callerID})
	if err != nil {
		return nil, r.dbe(err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("%w: %w", errs.ErrProfileNotFound, database.ErrNotFound)
	}
	out := &models.ProfileProjects{
		ActorID:    rows[0].ActorID,
		Visibility: models.ProfileVisibility(rows[0].ProfileVisibility),
		Items:      make([]models.PublicProject, 0, len(rows)),
	}
	for _, row := range rows {
		out.Items = appendPublicProject(out.Items, row.ProjectID, row.ProjectName, row.ProjectBrandSlug, row.ProjectLogoUrl, row.ProjectCreatedAt)
	}
	return out, nil
}

// appendPublicProject adds the project of a joined row. A profile without
// projects is one row with none.
func appendPublicProject(items []models.PublicProject, id *uuid.UUID, name, brandSlug, logoURL *string, createdAt *time.Time) []models.PublicProject {
	if id == nil || name == nil || brandSlug == nil || createdAt == nil {
		return items
	}
	return append(items, models.PublicProject{ID: *id, Name: *name, BrandSlug: *brandSlug, LogoURL: logoURL, CreatedAt: *createdAt})
}

func (r *Repo) HandleExists(ctx context.Context, handle string) (bool, error) {
	exists, err := r.db(ctx).HandleExists(ctx, &handle)
	if err != nil {
		return false, r.dbe(err)
	}
	return exists, nil
}

func (r *Repo) Get(ctx context.Context, actorID uuid.UUID) (*models.ActorProfile, error) {
	result, err := r.db(ctx).GetActorProfile(ctx, &actorID)
	return database.One(result, err, r.dbe, mapActorProfile)
}

func (r *Repo) GetPlatform(ctx context.Context, actorID uuid.UUID, caller models.ProfileCaller) (*models.ActorProfile, error) {
	result, err := r.db(ctx).GetVisiblePlatformProfile(ctx, sqlc.GetVisiblePlatformProfileParams{
		ActorID:  &actorID,
		CallerID: caller.ID,
	})
	return database.One(result, err, r.dbe, mapActorProfile)
}

func (r *Repo) GetProject(ctx context.Context, projectID, actorID uuid.UUID, caller models.ProfileCaller) (*models.ActorProfile, error) {
	result, err := r.db(ctx).GetVisibleProjectProfile(ctx, sqlc.GetVisibleProjectProfileParams{
		ActorID:         &actorID,
		ProjectID:       &projectID,
		CallerID:        caller.ID,
		CallerProjectID: caller.ProjectID,
		CallerType:      callerTypeString(caller.Type),
	})
	return database.One(result, err, r.dbe, mapActorProfile)
}

// ListOutdated returns profiles flagged as outdated. A nil projectID means
// the platform scope (actors with no project).
func (r *Repo) ListOutdated(ctx context.Context, projectID *uuid.UUID) ([]models.ActorProfile, error) {
	results, err := r.db(ctx).ListOutdatedProfiles(ctx, projectID)
	return database.Many(results, err, r.dbe, mapActorProfile)
}

func (r *Repo) ListByActorIDs(ctx context.Context, projectID uuid.UUID, actorIDs []uuid.UUID, caller models.ProfileCaller) ([]models.ActorProfile, error) {
	results, err := r.db(ctx).GetProjectActorProfilesByIDs(ctx, sqlc.GetProjectActorProfilesByIDsParams{
		ProjectID:       &projectID,
		ActorIds:        actorIDs,
		CallerID:        caller.ID,
		CallerProjectID: caller.ProjectID,
		CallerType:      callerTypeString(caller.Type),
	})
	return database.Many(results, err, r.dbe, mapActorProfile)
}

func (r *Repo) ListPlatformByActorIDs(ctx context.Context, actorIDs []uuid.UUID, caller models.ProfileCaller) ([]models.ActorProfile, error) {
	results, err := r.db(ctx).GetPlatformActorProfilesByIDs(ctx, sqlc.GetPlatformActorProfilesByIDsParams{
		ActorIds: actorIDs,
		CallerID: caller.ID,
	})
	return database.Many(results, err, r.dbe, mapActorProfile)
}

// SetMigrationState bumps the schema version pointer or toggles the
// outdated flag without touching the profile document itself.
func (r *Repo) SetMigrationState(ctx context.Context, actorID uuid.UUID, schemaVersion int, outdated bool) (*models.ActorProfile, error) {
	result, err := r.db(ctx).SetActorProfileMigrationState(ctx, sqlc.SetActorProfileMigrationStateParams{
		ActorID:       &actorID,
		SchemaVersion: schemaVersion,
		Outdated:      outdated,
	})
	return database.One(result, err, r.dbe, mapActorProfile)
}

func (r *Repo) Upsert(ctx context.Context, profile models.ActorProfile) (*models.ActorProfile, error) {
	var vis *string
	if profile.Visibility != "" {
		s := string(profile.Visibility)
		vis = &s
	}
	result, err := r.db(ctx).UpsertActorProfile(ctx, sqlc.UpsertActorProfileParams{
		ActorID:       &profile.ActorID,
		Handle:        profile.Handle,
		PfpUrl:        profile.PfpURL,
		Visibility:    vis,
		Profile:       profile.Profile,
		SchemaVersion: profile.SchemaVersion,
		Outdated:      profile.Outdated,
	})
	return database.One(result, err, r.dbe, mapActorProfile)
}

func (r *Repo) GetOrgProfile(ctx context.Context, orgID uuid.UUID) (*models.OrganizationProfile, error) {
	result, err := r.db(ctx).GetOrganizationProfile(ctx, &orgID)
	return database.One(result, err, r.dbe, mapOrgProfile)
}

func (r *Repo) UpdateOrgProfile(ctx context.Context, profile models.OrganizationProfile) (*models.OrganizationProfile, error) {
	result, err := r.db(ctx).UpdateOrganizationProfile(ctx, sqlc.UpdateOrganizationProfileParams{
		OrganizationID: &profile.OrganizationID,
		Profile:        profile.Profile,
		SchemaVersion:  profile.SchemaVersion,
		Outdated:       profile.Outdated,
		PfpUrl:         profile.PfpURL,
	})
	return database.One(result, err, r.dbe, mapOrgProfile)
}

func (r *Repo) SetOrgMigrationState(ctx context.Context, orgID uuid.UUID, schemaVersion int, outdated bool) (*models.OrganizationProfile, error) {
	result, err := r.db(ctx).SetOrganizationProfileMigrationState(ctx, sqlc.SetOrganizationProfileMigrationStateParams{
		OrganizationID: &orgID,
		SchemaVersion:  schemaVersion,
		Outdated:       outdated,
	})
	return database.One(result, err, r.dbe, mapOrgProfile)
}

func (r *Repo) ListOrgProfilesBehindVersion(ctx context.Context, version int) ([]models.OrganizationProfile, error) {
	results, err := r.db(ctx).ListOrgProfilesBehindVersion(ctx, version)
	return database.Many(results, err, r.dbe, mapOrgProfile)
}

func (r *Repo) ListPlatformProfilesBehindVersion(ctx context.Context, version int) ([]models.ActorProfile, error) {
	results, err := r.db(ctx).ListPlatformActorProfilesBehindVersion(ctx, version)
	return database.Many(results, err, r.dbe, mapActorProfile)
}
