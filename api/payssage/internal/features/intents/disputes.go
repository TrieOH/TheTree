package intents

import (
	"context"
	"errors"
	"payssage/internal/events"
	"payssage/models"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

func (o *Operations) ListDisputes(ctx context.Context, intentID uuid.UUID) ([]models.Dispute, error) {
	intent, err := o.GetIntent(ctx, intentID)
	if err != nil {
		return nil, err
	}
	return o.Refunds.ListDisputes(ctx, intent.ID)
}

// recordDispute saves what the provider says about a dispute, and its event
// when that's news.
func (o *Operations) recordDispute(ctx context.Context, intent *models.Intent, outbox *events.Outbox) error {
	if intent.ProviderDispute == nil {
		return nil
	}
	theirs := *intent.ProviderDispute
	theirs.IntentID = intent.ID
	dispute, err := o.Refunds.SaveDispute(ctx, theirs)
	if errors.Is(err, database.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	err = o.Events.Save(ctx, outbox, events.Dispute(intent, dispute))
	if err != nil || dispute.Status != models.DisputeStatusLost || intent.WalletID != o.UniventsWalletID {
		return err
	}
	// Univents only knows payment.refunded, and keeps the ticket until then.
	// This goes away with its rework.
	refunded := *intent
	refunded.Status = models.IntentStatusRefunded
	return o.Events.Save(ctx, outbox, events.Payment(&refunded, nil))
}
