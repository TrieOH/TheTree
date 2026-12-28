package reports

import (
	"context"
	"log/slog"
	"time"

	"github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.Daily("cleanup_reports", o.ForgetOld)}
}

// ForgetOld deletes the reports past their retention.
func (o *Operations) ForgetOld(ctx context.Context) error { return o.forgetOld(ctx, time.Now()) }

func (o *Operations) forgetOld(ctx context.Context, now time.Time) error {
	deleted, err := o.DB.DeleteOldProjectReports(ctx, RetentionCutoff(now))
	if err != nil {
		return err
	}
	if deleted > 0 {
		telemetry.Log().InfoContext(ctx, "applied the retention of reports", slog.Int64("reports", deleted))
	}
	return nil
}
