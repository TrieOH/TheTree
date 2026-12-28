package intents

import (
	"context"
	"uuid"

	"payssage/gen/db"
	"payssage/internal/features/webhook_events"
	"payssage/models"
)

func (o *Operations) ListDisputes(ctx context.Context, intentID uuid.UUID) ([]models.Dispute, error) {
	intent, err := o.GetIntent(ctx, intentID)
	if err != nil {
		return nil, err
	}
	return o.DB.ListDisputes(ctx, intent.ID)
}

// recordDispute saves what the provider says about a dispute, and its event
// when that's news.
func (o *Operations) recordDispute(ctx context.Context, intent *models.Intent, outbox *webhook_events.Outbox) error {
	if intent.ProviderDispute == nil {
		return nil
	}
	theirs := *intent.ProviderDispute
	theirs.IntentID = intent.ID
	dispute, err := o.DB.SaveDispute(ctx, db.SaveDisputeParams{
		IntentID: theirs.IntentID, ProviderDisputeID: theirs.ProviderDisputeID, AmountCents: theirs.AmountCents,
		Status: theirs.Status, Reason: theirs.Reason, RespondBy: theirs.RespondBy,
	})
	if err != nil || dispute == nil { // nothing new
		return err
	}
	return o.Events.Save(ctx, outbox, webhook_events.Dispute(intent, dispute))
}
