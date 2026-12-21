package ports

import (
	"context"
	"time"
	"uuid"

	"IdentityX/models"
)

// AuditWriter appends to the audit log. Features don't call it: they write
// through internal/audit, which redacts.
type AuditWriter interface {
	// Append writes the entry, on the context's transaction when it carries
	// one. Appending the same entry again changes nothing.
	Append(ctx context.Context, entry models.AuditEntry) error
}

// AuditReader reads the audit log. Each list is one view, limited to its
// scope; the caller checks who may see that scope.
type AuditReader interface {
	ListPlatform(ctx context.Context, in models.ListPlatformAuditLogInput, limit int) ([]models.AuditEntry, error)
	ListOrganization(ctx context.Context, organizationID uuid.UUID, f models.AuditFilter, limit int) ([]models.AuditEntry, error)
	ListProject(ctx context.Context, projectID uuid.UUID, f models.AuditFilter, limit int) ([]models.AuditEntry, error)
	ListUser(ctx context.Context, userID uuid.UUID, f models.AuditFilter, limit int) ([]models.AuditEntry, error)
	// ExportUser is everything ListUser would page through.
	ExportUser(ctx context.Context, userID uuid.UUID) ([]models.AuditEntry, error)
}

// AuditRetention removes expired entries, the only delete there is.
type AuditRetention interface {
	DeleteExpired(ctx context.Context, routineBefore, importantBefore time.Time) (int64, error)
}
