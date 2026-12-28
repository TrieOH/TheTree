package sessions

import (
	"context"
	"log/slog"
	"uuid"

	"IdentityX/gen/cachetags"
	"IdentityX/gen/db"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/telemetry"
)

// What every way to sign in (a password, a provider) does with a person's
// account.

// Reactivate brings a deactivated account back, with the personal projects
// paused along with it. Run it in a transaction, and call Reactivated once
// that commits.
func Reactivate(ctx context.Context, queries *db.DB, actor *models.Actor) error {
	err := queries.ReactivateActor(ctx, actor.ID)
	if err != nil || actor.ProjectID != nil {
		return err
	}
	return queries.ReactivatePersonalProjectsByOwner(ctx, &actor.ID)
}

// Reactivated shows the account's profile again, and its personal projects in
// the directory.
func Reactivated(ctx context.Context, actor *models.Actor) {
	actor.DeactivatedAt = nil
	httpcache.Purge(ctx, cachetags.Profile(actor.ID), cachetags.ProfilesByHandle, cachetags.Directory)
}

// TakeOver leaves an account without any way in from before, for whoever just
// proved its email when nobody had. Anyone could have signed up with that
// address, so the password and the linked providers go, and the legal
// acceptances stop counting. Run it in a transaction that also ends the
// account's sessions.
func TakeOver(ctx context.Context, queries *db.DB, actor *models.Actor) error {
	err := queries.TakeOverActor(ctx, actor.ID)
	if err != nil {
		return err
	}
	return queries.DisownLegalAcceptances(ctx, actor.ID)
}

// InvitationBackfiller notifies an account of the invitations sent to its
// email before it proved it.
type InvitationBackfiller interface {
	BackfillNotificationsForActor(ctx context.Context, actorID uuid.UUID, email string) error
}

// Verified delivers the invitations waiting for a platform actor that just
// proved its email. A failure is only logged: it never blocks the sign-in.
func Verified(ctx context.Context, invitations InvitationBackfiller, actor *models.Actor) {
	if actor.ProjectID != nil || actor.Email == nil || invitations == nil {
		return
	}
	err := invitations.BackfillNotificationsForActor(ctx, actor.ID, *actor.Email)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to backfill invitation notifications",
			slog.String("actor_id", actor.ID.String()),
			telemetry.Err(err),
		)
	}
}
