package jobs

import (
	"context"
	"errors"
	"log/slog"
	"uuid"

	"payssage/internal/notify"
	"payssage/models"
	"payssage/ports"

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

// FailWebhookDeliveryWorker marks a still-pending delivery failed, keeping
// the last attempt's response on the row, and tells the wallet's people.
type FailWebhookDeliveryWorker struct {
	deliveries ports.WebhookDeliveryRepo
	endpoints  ports.WebhookEndpointRepo
	jobs       libjobs.Enqueuer
}

func NewFailWebhookDeliveryWorker(deliveries ports.WebhookDeliveryRepo, endpoints ports.WebhookEndpointRepo, jobs libjobs.Enqueuer) *FailWebhookDeliveryWorker {
	return &FailWebhookDeliveryWorker{deliveries: deliveries, endpoints: endpoints, jobs: jobs}
}

func (w *FailWebhookDeliveryWorker) Work(ctx context.Context, args FailWebhookDeliveryArgs) error {
	delivery, err := w.deliveries.GetByID(ctx, args.DeliveryID)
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
	_, err = w.deliveries.Update(ctx, models.UpdateDeliveryParams{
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
	endpoint, err := w.endpoints.GetByID(ctx, delivery.EndpointID)
	if err != nil {
		return err
	}
	return w.jobs.Enqueue(ctx, notify.WalletArgs{WalletID: endpoint.WalletID, About: models.NotificationWebhookFailing, Reference: endpoint.ID})
}
