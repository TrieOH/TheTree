package jobs

import (
	"context"
	"log/slog"
	"time"

	"IdentityX/internal/audit"
	"IdentityX/ports"

	"github.com/TrieOH/ts/kit/telemetry"
)

// CleanupAuditLogArgs removes the audit entries past their retention: the
// only thing that ever deletes one.
type CleanupAuditLogArgs struct{}

func (CleanupAuditLogArgs) Kind() string { return "cleanup_audit_log" }

type CleanupAuditLogWorker struct {
	entries ports.AuditRetention
	now     func() time.Time
}

func NewCleanupAuditLogWorker(entries ports.AuditRetention) *CleanupAuditLogWorker {
	return &CleanupAuditLogWorker{entries: entries, now: time.Now}
}

func (w *CleanupAuditLogWorker) Work(ctx context.Context, _ CleanupAuditLogArgs) error {
	routineBefore, importantBefore := audit.Cutoffs(w.now())
	n, err := w.entries.DeleteExpired(ctx, routineBefore, importantBefore)
	if err != nil {
		return err
	}
	if n > 0 {
		telemetry.Log().InfoContext(ctx, "deleted expired audit entries", slog.Int64("count", n))
	}
	return nil
}
