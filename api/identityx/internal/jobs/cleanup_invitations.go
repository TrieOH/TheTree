package jobs

import (
	"context"

	"IdentityX/internal/features/transfers"
	"IdentityX/models"
	"IdentityX/ports"
)

// CleanupInvitationsArgs expires pending invitations whose expires_at has
// passed and resolves their linked in-app notifications as "expired". The
// ownership transfers nobody answered expire the same way.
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
	return transfers.ExpirePending(ctx, w.transfers, w.notifications)
}
