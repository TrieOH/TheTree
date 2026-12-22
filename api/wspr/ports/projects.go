package ports

import (
	"context"
	"uuid"

	"wspr/models"
)

// ProjectRepo stores projects and environments. callerID is who is asking:
// what they can't reach is not found, or left out of a list.
type ProjectRepo interface {
	Create(ctx context.Context, ownerID uuid.UUID, slug string) (*models.Project, error)
	List(ctx context.Context, callerID uuid.UUID) ([]models.Project, error)
	GetOwn(ctx context.Context, callerID uuid.UUID, owner, project string) (*models.Project, error)
	CreateEnvironment(ctx context.Context, projectID uuid.UUID, slug string) (*models.Environment, error)
	ListEnvironments(ctx context.Context, callerID, projectID uuid.UUID) ([]models.Environment, error)
	GetEnvironment(ctx context.Context, callerID uuid.UUID, ref models.EnvironmentRef) (*models.Environment, error)
	// LockEnvironment holds the environment until the transaction ends, and
	// answers its version. internal/envwrite is its only caller.
	LockEnvironment(ctx context.Context, id uuid.UUID) (version int64, err error)
	SetEnvironmentVersion(ctx context.Context, id uuid.UUID, version int64) error
}
