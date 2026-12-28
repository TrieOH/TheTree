package audit_log

import (
	"context"
	"log/slog"
	"time"

	"IdentityX/gen/db"

	"github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.Daily("cleanup_audit_log", o.ForgetOld)}
}

// ForgetOld removes the entries past their retention: the only thing that ever
// deletes one.
func (o *Operations) ForgetOld(ctx context.Context) error { return o.forgetOld(ctx, time.Now()) }

func (o *Operations) forgetOld(ctx context.Context, now time.Time) error {
	routineBefore, importantBefore := Cutoffs(now)
	n, err := o.DB.DeleteExpiredAuditEntries(ctx, db.DeleteExpiredAuditEntriesParams{
		RoutineBefore: routineBefore, ImportantBefore: importantBefore,
	})
	if err != nil {
		return err
	}
	if n > 0 {
		telemetry.Log().InfoContext(ctx, "deleted expired audit entries", slog.Int64("count", n))
	}
	return nil
}
