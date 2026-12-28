package invitations

import (
	"context"
	"log/slog"
	"time"

	"IdentityX/gen/db"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.Daily("cleanup_invitations", o.ExpirePending)}
}

// InvitationRetention is how long an invitation is kept after it was
// accepted, declined, revoked or expired.
const InvitationRetention = 30 * 24 * time.Hour

// ExpirePending expires the invitations nobody answered in time, with their
// notifications, and deletes those that ended InvitationRetention ago.
func (o *Operations) ExpirePending(ctx context.Context) error {
	expired, err := o.DB.ExpirePendingInvitations(ctx)
	if err != nil {
		return err
	}
	for _, inv := range expired {
		err = o.DB.ResolveNotificationsByReference(ctx, db.ResolveNotificationsByReferenceParams{
			Status:      string(models.InvitationStatusExpired),
			Kind:        inv.TargetKind.NotificationKind(),
			ReferenceID: &inv.ID,
		})
		if err != nil {
			return err
		}
	}
	deleted, err := o.DB.DeleteEndedInvitations(ctx, time.Now().Add(-InvitationRetention))
	if err != nil {
		return err
	}
	if deleted > 0 {
		telemetry.Log().InfoContext(ctx, "deleted invitations that ended", slog.Int64("count", deleted))
	}
	return nil
}
