package jobs

import (
	"context"
	"errors"
	"log/slog"
	"uuid"

	"payssage/internal/notify"
	"payssage/internal/sqlc"
	"payssage/models"

	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

// FailWebhookDeliveryArgs is enqueued when a webhook.deliver job exhausts its retries.
type FailWebhookDeliveryArgs struct {
	DeliveryID uuid.UUID `json:"delivery_id"`
}

func (FailWebhookDeliveryArgs) Kind() string { return "webhook.fail" }

func FailDelivery(job DeliverWebhookArgs) libjobs.Job {
	return FailWebhookDeliveryArgs(job)
}

// Fail marks a still-pending delivery failed, keeping the last attempt's
// response on the row, and tells the wallet's people.
func (d Deps) Fail(ctx context.Context, args FailWebhookDeliveryArgs) error {
	delivery, err := d.DB.GetWebhookDeliveryByID(ctx, args.DeliveryID)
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
	_, err = d.DB.UpdateWebhookDelivery(ctx, sqlc.UpdateWebhookDeliveryParams{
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
	endpoint, err := d.DB.GetWebhookEndpointByID(ctx, delivery.EndpointID)
	if err != nil {
		return err
	}
	return d.Jobs.Enqueue(ctx, notify.WalletArgs{WalletID: endpoint.WalletID, About: models.NotificationWebhookFailing, Reference: endpoint.ID})
}
