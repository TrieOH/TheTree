package moderation

import (
	"context"
	"log/slog"
	"time"

	"github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.Daily("cleanup_moderation", o.ForgetOld)}
}

// ForgetOld applies the retention of lifted bans and warnings. A ban in effect
// stays for as long as it stands.
func (o *Operations) ForgetOld(ctx context.Context) error { return o.forgetOld(ctx, time.Now()) }

func (o *Operations) forgetOld(ctx context.Context, now time.Time) error {
	_, err := o.DB.ForgetIdentitiesOfDeletedProjects(ctx)
	if err != nil {
		return err
	}
	bans, err := o.DB.DeleteOldLiftedBans(ctx, RetentionCutoff(now))
	if err != nil {
		return err
	}
	warnings, err := o.DB.DeleteOldProjectWarnings(ctx, RetentionCutoff(now))
	if err != nil {
		return err
	}
	if bans > 0 || warnings > 0 {
		telemetry.Log().InfoContext(ctx, "applied the retention of past bans", slog.Int64("bans_and_warnings", bans+warnings))
	}
	return nil
}
