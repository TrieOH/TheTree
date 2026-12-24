package webhooks

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"payssage/errs"
	"payssage/internal/authz"
	"payssage/internal/features/webhooks/jobs"
	"payssage/internal/providers"
	"payssage/models"
	"payssage/ports"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

type Deps struct {
	Jobs       libjobs.Enqueuer
	Events     ports.WebhookEventRepo
	Endpoints  ports.WebhookEndpointRepo
	Deliveries ports.WebhookDeliveryRepo
	Authz      *authz.Service
	Registry   providers.PaymentProviders
	Tx         database.TxRunner
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// dispatchDeliveries commits pending delivery rows before enqueueing jobs so
// workers always see committed rows. Enqueue failures are logged rather than
// returned; webhook.redrive sweeps unattempted pending rows.
func (o *Operations) dispatchDeliveries(ctx context.Context, event *models.WebhookEvent) error {
	endpoints, err := o.Endpoints.ListByWallet(ctx, event.WalletID)
	if err != nil {
		return fmt.Errorf("list webhook endpoints: %w", err)
	}
	if len(endpoints) == 0 {
		return nil
	}

	created := make([]uuid.UUID, 0, len(endpoints))
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		for _, endpoint := range endpoints {
			v7 := uuid.NewV7()

			delivery, err := o.Deliveries.Create(ctx, models.WebhookDelivery{
				ID:         v7,
				EndpointID: endpoint.ID,
				EventID:    event.ID,
				Status:     models.WebhookDeliveryStatusPending,
			})
			if err != nil {
				if errors.Is(err, database.ErrUniqueViolation) {
					continue
				}
				return fmt.Errorf("create webhook delivery: %w", err)
			}
			created = append(created, delivery.ID)
		}
		return nil
	})
	if err != nil {
		return err
	}

	for _, id := range created {
		err = o.Jobs.Enqueue(ctx, jobs.DeliverWebhookArgs{DeliveryID: id})
		if err != nil {
			telemetry.Log().ErrorContext(ctx, "webhook delivery: enqueue failed, left for redrive",
				slog.String("delivery_id", id.String()),
				telemetry.Err(err),
			)
		}
	}
	return nil
}

func (o *Operations) Receive(ctx context.Context, payload models.ReceiveWebhookInput) error {
	providerEnum, err := providers.FromString(ctx, payload.Provider)
	if err != nil {
		return errs.ErrUnknownWebhookProvider
	}
	handler, ok := o.Registry.Webhooks[providerEnum]
	if !ok {
		return errs.ErrWebhookNotImplemented
	}

	err = handler.VerifySignature(ctx, payload.Request, payload.RawBody)
	if err != nil {
		return err
	}

	result, err := handler.Parse(ctx, payload.Request, payload.RawBody)
	if err != nil {
		if ignorable(err) {
			telemetry.Log().InfoContext(ctx, "webhook acknowledged, not processed",
				slog.String("provider", payload.Provider),
				telemetry.Err(err),
			)
			return nil
		}
		return err
	}
	event := models.WebhookEvent{
		ID:           uuid.NewV7(),
		WalletID:     result.WalletID,
		IntentID:     result.IntentID,
		Provider:     payload.Provider,
		ExternalID:   result.ExternalID,
		EventType:    result.EventType,
		StatusDetail: result.StatusDetail,
		Payload:      payload.RawBody,
	}

	created, err := o.Events.Create(ctx, event)
	if err != nil {
		if errors.Is(err, database.ErrUniqueViolation) {
			return nil
		}
		return fmt.Errorf("persist webhook event: %w", err)
	}

	return o.dispatchDeliveries(ctx, created)
}

// ignorable reports whether a webhook Parse failure is one to acknowledge
// and drop rather than fail (which makes the provider retry).
func ignorable(err error) bool {
	if errors.Is(err, database.ErrNotFound) {
		return true
	}
	var unhandled *errs.UnhandledWebhookEventError
	var noIntent *errs.WebhookIntentNotFoundError
	var perr *errs.ProviderError
	return errors.As(err, &unhandled) ||
		errors.As(err, &noIntent) ||
		(errors.As(err, &perr) && perr.Status == http.StatusNotFound)
}
