package audit_log

import (
	"context"

	"IdentityX/models"
)

// ProfileSchemaSet records a profile schema that was written over old, nil
// for a scope's first one. Setting the same schema again keeps its version,
// and leaves no entry. It's here because schemas are set in two places: by an
// admin, and at every boot for the embedded ones.
//
// The write runs outside a transaction because what was written is kept in
// memory, and a rollback would leave that wrong.
func ProfileSchemaSet(ctx context.Context, log *Log, old, saved *models.ProjectProfileSchema) {
	if old != nil && old.Version == saved.Version && old.Active == saved.Active {
		return
	}
	event := Event{
		Action: models.AuditProfileSchemaUpdated,
		// A schema has no id of its own: a project's is known by the
		// project, and the platform's by its scope.
		Target:    saved.ProjectID,
		ProjectID: saved.ProjectID,
		After:     Fields{"scope": saved.Scope, "version": saved.Version, "active": saved.Active},
	}
	if old != nil {
		event.Before = Fields{"version": old.Version, "active": old.Active}
	}
	log.Observe(ctx, event)
}
