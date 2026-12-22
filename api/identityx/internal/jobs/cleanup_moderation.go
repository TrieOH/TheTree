package jobs

import (
	"context"
	"log/slog"
	"time"

	"IdentityX/internal/features/moderation"
	"IdentityX/internal/features/reports"

	"github.com/TrieOH/ts/kit/telemetry"
)

// CleanupModerationArgs applies the retention of reports, lifted bans and
// warnings. A ban in effect stays for as long as it stands.
type CleanupModerationArgs struct{}

func (CleanupModerationArgs) Kind() string { return "cleanup_moderation" }

type CleanupModerationWorker struct {
	moderation *moderation.Repo
	reports    *reports.Repo
	now        func() time.Time
}

func NewCleanupModerationWorker(m *moderation.Repo, r *reports.Repo) *CleanupModerationWorker {
	return &CleanupModerationWorker{moderation: m, reports: r, now: time.Now}
}

func (w *CleanupModerationWorker) Work(ctx context.Context, _ CleanupModerationArgs) error {
	reported, err := w.reports.DeleteOld(ctx, reports.RetentionCutoff(w.now()))
	if err != nil {
		return err
	}
	moderated, err := w.moderation.DeleteOld(ctx, moderation.RetentionCutoff(w.now()))
	if err != nil {
		return err
	}
	if reported > 0 || moderated > 0 {
		telemetry.Log().InfoContext(ctx, "applied the retention of reports and past bans",
			slog.Int64("reports", reported), slog.Int64("bans_and_warnings", moderated))
	}
	return nil
}
