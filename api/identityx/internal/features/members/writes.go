package members

import (
	"context"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/internal/features/audit_log"
	"IdentityX/models"
)

// writes is what differs between an organization and a project when its
// members change. One of the two IDs is set.
type writes struct {
	projectID, orgID           *uuid.UUID
	removed, left, roleChanged models.AuditAction
	drop                       func(ctx context.Context, queries *db.DB, actorID uuid.UUID) error
}

func (w writes) event(action models.AuditAction, actorID uuid.UUID) audit_log.Event {
	return audit_log.Event{Action: action, Target: &actorID, ProjectID: w.projectID, OrganizationID: w.orgID}
}

func orgWrites(id uuid.UUID) writes {
	return writes{
		orgID:   &id,
		removed: models.AuditOrganizationMemberRemoved, left: models.AuditOrganizationMemberLeft, roleChanged: models.AuditOrganizationMemberRoleChanged,
		drop: func(ctx context.Context, queries *db.DB, actorID uuid.UUID) error {
			return queries.RemoveOrganizationMember(ctx, db.RemoveOrganizationMemberParams{ActorID: actorID, OrganizationID: id})
		},
	}
}

// projectWrites is about direct members: whoever is there through the project's
// organization is the organization's to change.
func projectWrites(id uuid.UUID) writes {
	return writes{
		projectID: &id,
		removed:   models.AuditProjectMemberRemoved, left: models.AuditProjectMemberLeft, roleChanged: models.AuditProjectMemberRoleChanged,
		drop: func(ctx context.Context, queries *db.DB, actorID uuid.UUID) error {
			return queries.RemoveProjectMember(ctx, db.RemoveProjectMemberParams{ActorID: actorID, ProjectID: id})
		},
	}
}
