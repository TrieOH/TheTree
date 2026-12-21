package projects

import (
	"context"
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

func (r *Repo) ListProjects(ctx context.Context) ([]models.Project, error) {
	rows, err := database.Queries(ctx, r.q).ListProjects(ctx)
	return database.Many(rows, err, r.dbe, mapProject)
}

func mapProject(row sqlc.Project) models.Project {
	return models.Project{
		ID:        row.ID,
		Slug:      row.Slug,
		Name:      row.Name,
		CreatedAt: row.CreatedAt,
	}
}
