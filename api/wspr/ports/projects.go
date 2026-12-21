package ports

import (
	"context"
	"wspr/models"
)

// ProjectRepo is what the projects feature needs from storage.
type ProjectRepo interface {
	ListProjects(ctx context.Context) ([]models.Project, error)
}
