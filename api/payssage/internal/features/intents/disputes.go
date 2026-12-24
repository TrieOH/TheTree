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
	return o.Events.Save(ctx, outbox, events.Dispute(intent, dispute))
}
