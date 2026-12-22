package jobs

import (
	"context"
	"log/slog"
	"time"

	"IdentityX/internal/features/transfers"
	"IdentityX/models"
	"IdentityX/ports"

	"github.com/TrieOH/ts/kit/telemetry"
)

// InvitationRetention is how long an invitation is kept after it was
// accepted, declined, revoked or expired.
const InvitationRetention = 30 * 24 * time.Hour

// CleanupInvitationsArgs expires pending invitations whose expires_at has
// passed and resolves their linked in-app notifications as "expired". The
// ownership transfers nobody answered expire the same way. Invitations that
// ended InvitationRetention ago are deleted.
type CleanupInvitationsArgs struct{}

func (CleanupInvitationsArgs) Kind() string { return "cleanup_invitations" }

type CleanupInvitationsWorker struct {
	invitations   ports.InvitationRepo
	notifications ports.NotificationRepo
	transfers     ports.TransferRepo
}

func NewCleanupInvitationsWorker(invitations ports.InvitationRepo, notifications ports.NotificationRepo, transfers ports.TransferRepo) *CleanupInvitationsWorker {
	return &CleanupInvitationsWorker{
		invitations:   invitations,
		notifications: notifications,
		transfers:     transfers,
	}
}

func (w *CleanupInvitationsWorker) Work(ctx context.Context, _ CleanupInvitationsArgs) error {
	expired, err := w.invitations.ExpirePending(ctx)
	if err != nil {
		return err
	}
	for _, inv := range expired {
		kind := "org_invitation"
		if inv.TargetKind == models.InvitationTargetKindProject {
			kind = "project_invitation"
		}
		err = w.notifications.ResolveByReference(ctx, kind, inv.ID, string(models.InvitationStatusExpired))
		if err != nil {
			return err
		}
	}
	deleted, err := w.invitations.DeleteEnded(ctx, time.Now().Add(-InvitationRetention))
	if err != nil {
		return err
	}
	if deleted > 0 {
		telemetry.Log().InfoContext(ctx, "deleted invitations that ended", slog.Int64("count", deleted))
	}
	return transfers.ExpirePending(ctx, w.transfers, w.notifications)
}
