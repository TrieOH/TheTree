package ports

import (
	"context"
	"payssage/models"
)

type AuditRepo interface {
	Append(ctx context.Context, entry models.AuditEntry) error
	List(ctx context.Context, scope models.AuditScope, filter models.AuditFilter, limit int) ([]models.AuditEntry, error)
	DeleteExpired(ctx context.Context) error
}
