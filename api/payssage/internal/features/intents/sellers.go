package intents

import (
	"context"
	"errors"
	"log/slog"
	"payssage/internal/sqlc"
	"payssage/models"
	"uuid"

	"github.com/TrieOH/ts/kit/telemetry"
)

// ReleaseSeller ends a seller's open payments through one app, while Payssage
// still can. What can't be cancelled is marked as unfollowed: without the
// seller's token nobody will know how it ends.
func (o *Operations) ReleaseSeller(ctx context.Context, sellerID uuid.UUID, app models.AppKey) error {
	open, err := o.DB.ListOpenIntentsBySeller(ctx, sqlc.ListOpenIntentsBySellerParams{SellerID: sellerID, Sandbox: app.Sandbox, CollectorID: app.CollectorID})
	if err != nil {
		return err
	}
	for i := range open {
		_, failed := o.cancel(ctx, &open[i])
		if failed == nil {
			continue
		}
		telemetry.Log().WarnContext(ctx, "payment no longer followed", slog.String("intent_id", open[i].ID.String()), telemetry.Err(failed))
		err = errors.Join(err, o.DB.UnfollowIntent(ctx, open[i].ID))
	}
	return err
}
