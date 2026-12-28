package webhook_deliveries

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"payssage/gen/db"
	"payssage/models"

	"github.com/TrieOH/ts/kit/telemetry"
)

const (
	// redriveAfter is how old an unattempted delivery must be before the
	// sweep assumes its enqueue was lost; long enough that a delivery whose
	// job is only queued is not enqueued twice.
	redriveAfter = 2 * time.Minute
	redriveBatch = 100
)

// Redrive queues the deliveries whose job was lost again. The rows are committed
// first and queued after, so a crash or a failed enqueue in between leaves a
// pending row that no job would ever pick up.
func (o *Operations) Redrive(ctx context.Context) error {
	unsent, err := o.DB.ListUnsentWebhookDeliveries(ctx, db.ListUnsentWebhookDeliveriesParams{
		CreatedBefore: time.Now().Add(-redriveAfter), MaxRows: redriveBatch,
	})
	if err != nil {
		return err
	}

	var errs []error
	for _, delivery := range unsent {
		err = o.Queue.WebhookDeliver(ctx, models.WebhookDeliveryJob{DeliveryID: delivery.ID})
		if err != nil {
			errs = append(errs, err)
		}
	}
	if len(unsent) > 0 {
		telemetry.Log().WarnContext(ctx, "webhook delivery: redrove unsent deliveries",
			slog.Int("found", len(unsent)),
			slog.Int("failed", len(errs)),
		)
	}
	return errors.Join(errs...)
}
