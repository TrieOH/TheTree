package ports

import (
	"IdentityX/models"
	"context"
	"uuid"
)

// ProfileSchemaRepo persists profile schemas. A nil projectID is the
// platform-wide default for that scope.
type ProfileSchemaRepo interface {
	Get(ctx context.Context, scope models.ProfileSchemaScope, projectID *uuid.UUID) (*models.ProjectProfileSchema, error)
	Upsert(ctx context.Context, schema models.ProjectProfileSchema) (*models.ProjectProfileSchema, error)
}
