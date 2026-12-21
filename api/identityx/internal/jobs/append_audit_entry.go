package jobs

import (
	"context"

	"IdentityX/internal/audit"
	"IdentityX/ports"
)

// AppendAuditEntryWorker writes an audit entry whose own write failed (see
// audit.Log.Observe). Appending one that did land changes nothing.
type AppendAuditEntryWorker struct {
	entries ports.AuditWriter
}

func NewAppendAuditEntryWorker(entries ports.AuditWriter) *AppendAuditEntryWorker {
	return &AppendAuditEntryWorker{entries: entries}
}

func (w *AppendAuditEntryWorker) Work(ctx context.Context, args audit.AppendArgs) error {
	return w.entries.Append(ctx, args.Entry)
}
