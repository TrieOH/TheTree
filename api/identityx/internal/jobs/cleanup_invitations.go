package jobs

import (
	"context"

	"IdentityX/models"
	"IdentityX/ports"
)

// CleanupInvitationsArgs expires pending invitations whose expires_at has
// passed and resolves their linked in-app notifications as "expired".
type CleanupInvitationsArgs struct{}

func (CleanupInvitationsArgs) Kind() string { return "cleanup_invitations" }

type CleanupInvitationsWorker struct {
	invitations   ports.InvitationRepo
	notifications ports.NotificationRepo
}

func NewCleanupInvitationsWorker(invitations ports.InvitationRepo, notifications ports.NotificationRepo) *CleanupInvitationsWorker {
	return &CleanupInvitationsWorker{
		invitations:   invitations,
		notifications: notifications,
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
	return nil
}
