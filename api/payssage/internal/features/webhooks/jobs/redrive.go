package jobs

import (
	"context"
	"errors"
	"log/slog"
	"payssage/internal/sqlc"
	"time"

	"github.com/TrieOH/ts/kit/telemetry"
)

// RedriveJob re-enqueues deliveries whose enqueue was
// lost. Dispatch commits the delivery rows first and enqueues after, so a
// crash or a failed enqueue in between leaves a pending row no job will
// ever pick up; this periodic sweep finds those and enqueues them again.
const RedriveJob = "webhook.redrive"

const (
	// redriveAfter is how old an unattempted delivery must be before the
	// sweep assumes its enqueue was lost; long enough that a delivery whose
	// job is only queued is not enqueued twice.
	redriveAfter = 2 * time.Minute
	redriveBatch = 100
)

// Redrive enqueues the unsent deliveries again.
func (d Deps) Redrive(ctx context.Context) error {
	unsent, err := d.DB.ListUnsentWebhookDeliveries(ctx, sqlc.ListUnsentWebhookDeliveriesParams{
		CreatedBefore: time.Now().Add(-redriveAfter), MaxRows: redriveBatch,
	})
	if err != nil {
		return err
	}

	var errs []error
	for _, delivery := range unsent {
		err = d.Jobs.Enqueue(ctx, DeliverWebhookArgs{DeliveryID: delivery.ID})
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
