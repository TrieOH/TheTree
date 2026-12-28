package webhook_deliveries

import (
	"context"
	"errors"
	"log/slog"

	"payssage/gen/db"
	"payssage/models"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/telemetry"
)

// Fail is what happens when the tries of a delivery run out: it marks a still-pending delivery failed, keeping the last attempt's
// response on the row, and tells the wallet's people.
func (o *Operations) Fail(ctx context.Context, args models.WebhookDeliveryJob) error {
	delivery, err := o.DB.GetWebhookDeliveryByID(ctx, args.DeliveryID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil
		}
		return err
	}
	if delivery.Status != models.WebhookDeliveryStatusPending {
		return nil
	}

	telemetry.Log().WarnContext(ctx, "webhook delivery: giving up after retries",
		slog.String("delivery_id", delivery.ID.String()),
		slog.Int("attempts", delivery.Attempts),
	)
	_, err = o.DB.UpdateWebhookDelivery(ctx, db.UpdateWebhookDeliveryParams{
		ID:              delivery.ID,
		Status:          models.WebhookDeliveryStatusFailed,
		Attempts:        delivery.Attempts,
		LastAttemptedAt: delivery.LastAttemptedAt,
		ResponseStatus:  delivery.ResponseStatus,
		ResponseBody:    delivery.ResponseBody,
	})
	if err != nil {
		return err
	}
	endpoint, err := o.DB.GetWebhookEndpointByID(ctx, delivery.EndpointID)
	if err != nil {
		return err
	}
	return o.Queue.NotificationWallet(ctx, models.WalletNotice{WalletID: endpoint.WalletID, About: models.NotificationWebhookFailing, Reference: endpoint.ID})
}
