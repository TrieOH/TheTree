// Package events tells the tenants' apps what happened to a payment.
package events

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"uuid"

	"payssage/errs"
	"payssage/internal/features/webhooks/jobs"
	"payssage/models"
	"payssage/ports"

	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

type Emitter struct {
	Events     ports.WebhookEventRepo
	Endpoints  ports.WebhookEndpointRepo
	Deliveries ports.WebhookDeliveryRepo
	Jobs       libjobs.Enqueuer
	Tx         database.TxRunner
}

// Payment sends payment.<status> for an intent. payload is the provider's
// message, or nil when Payssage found out by itself. The same status of the
// same payment is only ever sent once, so everything that learns about it
// can call this.
func (e *Emitter) Payment(ctx context.Context, intent *models.Intent, payload json.RawMessage) error {
	if payload == nil {
		payload = json.RawMessage(`{}`)
	}
	external := intent.ID.String()
	if id := intent.TransactionID(); id != "" {
		external = id
	}
	return e.emit(ctx, models.WebhookEvent{
		WalletID: intent.WalletID, IntentID: intent.ID, Provider: intent.Provider, ExternalID: external,
		EventType: "payment." + string(intent.Status), StatusDetail: (*string)(intent.StatusDetail), Payload: payload,
	})
}

// emit saves the event and a delivery per endpoint together, so an event
// never exists without its deliveries, and queues them after. A delivery that
// couldn't be queued is found by webhook.redrive.
func (e *Emitter) emit(ctx context.Context, event models.WebhookEvent) error {
	var queued []uuid.UUID
	err := e.Tx.WithinTx(ctx, func(ctx context.Context) error {
		created, err := e.Events.Create(ctx, event)
		if err != nil {
			return err
		}
		endpoints, err := e.Endpoints.ListByWallet(ctx, event.WalletID)
		if err != nil {
			return fmt.Errorf("list webhook endpoints: %w", err)
		}
		for _, endpoint := range endpoints {
			delivery, err := e.Deliveries.Create(ctx, models.WebhookDelivery{
				EndpointID: endpoint.ID, EventID: created.ID, Status: models.WebhookDeliveryStatusPending,
			})
			if err != nil {
				return fmt.Errorf("create webhook delivery: %w", err)
			}
			queued = append(queued, delivery.ID)
		}
		return nil
	})
	if errors.Is(err, errs.ErrWebhookEventExists) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("save webhook event: %w", err)
	}
	for _, id := range queued {
		err = e.Jobs.Enqueue(ctx, jobs.DeliverWebhookArgs{DeliveryID: id})
		if err != nil {
			telemetry.Log().ErrorContext(ctx, "webhook delivery: enqueue failed, left for redrive",
				slog.String("delivery_id", id.String()), telemetry.Err(err))
		}
	}
	return nil
}
