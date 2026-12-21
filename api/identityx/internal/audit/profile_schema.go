package audit

import (
	"context"
	"errors"

	"IdentityX/models"
	"IdentityX/ports"

	"github.com/TrieOH/ts/kit/database"
)

// UpsertProfileSchema sets a profile schema and records the change, if there
// was one: setting the same schema again keeps its version, and leaves no
// entry. It's here because two features set schemas: profile_schemas for an
// admin, and profiles for the embedded ones at every boot.
//
// The write runs outside a transaction because the repo caches what it
// wrote, and a rollback would leave the cache wrong.
func (l *Log) UpsertProfileSchema(ctx context.Context, schemas ports.ProfileSchemaRepo, schema models.ProjectProfileSchema) (*models.ProjectProfileSchema, error) {
	if l == nil {
		return schemas.Upsert(ctx, schema)
	}
	old, err := schemas.Get(ctx, schema.Scope, schema.ProjectID)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return nil, err
	}
	saved, err := schemas.Upsert(ctx, schema)
	if err != nil {
		return nil, err
	}
	if old != nil && old.Version == saved.Version && old.Active == saved.Active {
		return saved, nil
	}
	event := Event{
		Action: models.AuditProfileSchemaUpdated,
		// A schema has no id of its own: a project's is known by the
		// project, and the platform's by its scope.
		Target:    schema.ProjectID,
		ProjectID: schema.ProjectID,
		After:     Fields{"scope": schema.Scope, "version": saved.Version, "active": saved.Active},
	}
	if old != nil {
		event.Before = Fields{"version": old.Version, "active": old.Active}
	}
	l.Observe(ctx, event)
	return saved, nil
}
