package projects

import (
	"context"
	"uuid"

	"wspr/errs"
	"wspr/internal/sqlc"
	"wspr/models"
	"wspr/ports"

	"github.com/TrieOH/ts/kit/database"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.ProjectRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{q: q, dbe: database.NewErrorHandler(errs.ErrProjectNotFound)}
}

func (r *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, r.q) }

func mapProject(p sqlc.Project, owner string) models.Project {
	return models.Project{ID: p.ID, Owner: owner, Slug: p.Slug, CreatedAt: p.CreatedAt}
}

// Only a project's owner reaches its environments so far, and an owner
// manages all of them.
func mapEnvironment(e sqlc.Environment) models.Environment {
	return models.Environment{ID: e.ID, Slug: e.Slug, Version: e.Version, Role: models.RoleManage, CreatedAt: e.CreatedAt}
}

// Create leaves the project's Owner empty: the row only has the owner's ID.
func (r *Repo) Create(ctx context.Context, ownerID uuid.UUID, slug string) (*models.Project, error) {
	row, err := r.db(ctx).CreateProject(ctx, sqlc.CreateProjectParams{OwnerID: ownerID, Slug: slug})
	return database.One(row, err, r.dbe, func(p sqlc.Project) models.Project { return mapProject(p, "") })
}

func (r *Repo) List(ctx context.Context, callerID uuid.UUID) ([]models.Project, error) {
	rows, err := r.db(ctx).ListProjects(ctx, callerID)
	return database.Many(rows, err, r.dbe, func(row sqlc.ListProjectsRow) models.Project {
		return mapProject(row.Project, row.Handle)
	})
}

func (r *Repo) GetOwn(ctx context.Context, callerID uuid.UUID, owner, project string) (*models.Project, error) {
	row, err := r.db(ctx).GetOwnProject(ctx, sqlc.GetOwnProjectParams{Owner: owner, Project: project, CallerID: callerID})
	return database.One(row, err, r.dbe, func(row sqlc.GetOwnProjectRow) models.Project {
		return mapProject(row.Project, row.Handle)
	})
}

func (r *Repo) CreateEnvironment(ctx context.Context, projectID uuid.UUID, slug string) (*models.Environment, error) {
	row, err := r.db(ctx).CreateEnvironment(ctx, sqlc.CreateEnvironmentParams{ProjectID: projectID, Slug: slug})
	return database.One(row, err, r.dbe, mapEnvironment)
}

func (r *Repo) ListEnvironments(ctx context.Context, callerID, projectID uuid.UUID) ([]models.Environment, error) {
	rows, err := r.db(ctx).ListEnvironments(ctx, sqlc.ListEnvironmentsParams{ProjectID: projectID, CallerID: callerID})
	return database.Many(rows, err, r.dbe, mapEnvironment)
}

func (r *Repo) GetEnvironment(ctx context.Context, callerID uuid.UUID, ref models.EnvironmentRef) (*models.Environment, error) {
	row, err := r.db(ctx).GetEnvironment(ctx, sqlc.GetEnvironmentParams{
		Owner: ref.Owner, Project: ref.Project, Environment: ref.Environment, CallerID: callerID,
	})
	if err != nil {
		return nil, r.dbe(err, errs.ErrEnvironmentNotFound)
	}
	env := new(mapEnvironment(row))
	return env, nil
}

func (r *Repo) LockEnvironment(ctx context.Context, id uuid.UUID) (int64, error) {
	version, err := r.db(ctx).LockEnvironment(ctx, id)
	return version, r.dbe(err, errs.ErrEnvironmentNotFound)
}

func (r *Repo) SetEnvironmentVersion(ctx context.Context, id uuid.UUID, version int64) error {
	return r.dbe(r.db(ctx).SetEnvironmentVersion(ctx, sqlc.SetEnvironmentVersionParams{ID: id, Version: version}))
}
