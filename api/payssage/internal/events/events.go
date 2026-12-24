// Package events tells the tenants' apps what happened.
package events

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"uuid"

	"payssage/internal/alerts"
	"payssage/internal/features/webhooks/jobs"
	"payssage/internal/notify"
	"payssage/internal/sqlc"
	"payssage/models"

	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

// Internal hides an error that no caller can do anything about, like an event
// that couldn't be saved. It keeps the text for the logs and answers 500.
func Internal(doing string, err error) error { return errors.New(doing + ": " + err.Error()) }

type Emitter struct {
	DB   *sqlc.DB
	Jobs libjobs.Enqueuer
	Tx   database.TxRunner
}

// Payment is payment.<status> for an intent. payload is the provider's
// message, or nil when Payssage found out by itself. The same status of the
// same payment is one event, so everything that learns about it can save it.
func Payment(intent *models.Intent, payload json.RawMessage) models.WebhookEvent {
	if payload == nil {
		payload = json.RawMessage(`{}`)
	}
	external := intent.ID.String()
	if id := intent.TransactionID(); id != "" {
		external = id
	}
	return models.WebhookEvent{
		WalletID: intent.WalletID, IntentID: &intent.ID, Sandbox: intent.Sandbox, Provider: intent.Provider, ExternalID: external,
		EventType: "payment." + string(intent.Status), StatusDetail: (*string)(intent.StatusDetail), Payload: payload,
	}
}

// Refund is refund.succeeded or refund.failed, with the refund as the
// payload.
func Refund(intent *models.Intent, refund *models.Refund) models.WebhookEvent {
	return models.WebhookEvent{
		WalletID: intent.WalletID, IntentID: &intent.ID, Sandbox: intent.Sandbox, Provider: intent.Provider, ExternalID: refund.ID.String(),
		EventType: "refund." + string(refund.Status), Payload: asJSON(refund),
	}
}

// Dispute is dispute.opened, dispute.won or dispute.lost, with the dispute as
// the payload.
func Dispute(intent *models.Intent, dispute *models.Dispute) models.WebhookEvent {
	return models.WebhookEvent{
		WalletID: intent.WalletID, IntentID: &intent.ID, Sandbox: intent.Sandbox, Provider: intent.Provider, ExternalID: dispute.ID.String(),
		EventType: "dispute." + string(dispute.Status), Payload: asJSON(dispute),
	}
}

// Seller is seller.connected or seller.disconnected. It is how an app learns
// about a seller: nothing about them goes through the browser.
func Seller(what string, seller *models.Seller, reference string) models.WebhookEvent {
	return models.WebhookEvent{
		WalletID: seller.WalletID, Sandbox: seller.Sandbox, Provider: seller.Provider, ExternalID: uuid.NewV7().String(),
		EventType: "seller." + what, Payload: asJSON(struct {
			*models.Seller

			Reference string `json:"reference"`
		}{seller, reference}),
	}
}

func asJSON(v any) json.RawMessage {
	raw, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage(`{}`) // our own types always marshal
	}
	return raw
}

// Outbox holds what was saved and still has to be queued: deliveries to the
// apps, and what people should know.
type Outbox struct {
	deliveries []uuid.UUID
	notices    []notify.WalletArgs
}

// Waiting is an outbox of deliveries saved before.
func Waiting(deliveries []models.WebhookDelivery) *Outbox {
	outbox := &Outbox{}
	for _, delivery := range deliveries {
		outbox.deliveries = append(outbox.deliveries, delivery.ID)
	}
	return outbox
}

// Test sends a made-up event to one endpoint. It says sandbox, so an app that
// takes it for a real one hands nothing out.
func (e *Emitter) Test(ctx context.Context, endpoint *models.WebhookEndpoint) (*models.WebhookDelivery, error) {
	var delivery *models.WebhookDelivery
	err := e.Tx.WithinTx(ctx, func(ctx context.Context) error {
		event, err := e.create(ctx, models.WebhookEvent{
			WalletID: endpoint.WalletID, Sandbox: true, Provider: "payssage", ExternalID: uuid.NewV7().String(),
			EventType: models.WebhookEventTest, Payload: json.RawMessage(`{"hello":"from Payssage"}`),
		})
		if err != nil {
			return Internal("save test event", err)
		}
		delivery, err = e.DB.CreateWebhookDelivery(ctx, sqlc.CreateWebhookDeliveryParams{
			EndpointID: endpoint.ID, EventID: event.ID, Status: models.WebhookDeliveryStatusPending,
		})
		if err != nil {
			return Internal("save test event", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	e.Send(ctx, Waiting([]models.WebhookDelivery{*delivery}))
	return delivery, nil
}

// notices are the events people hear about, and not only apps.
var notices = map[string]models.NotificationKind{
	"dispute.opened":   models.NotificationDisputeOpened,
	"dispute.lost":     models.NotificationDisputeLost,
	"refund.succeeded": models.NotificationHighRefunds, // if there were many
}

// create saves an event, or answers nil when it was saved before.
func (e *Emitter) create(ctx context.Context, event models.WebhookEvent) (*models.WebhookEvent, error) {
	return e.DB.CreateWebhookEvent(ctx, sqlc.CreateWebhookEventParams{
		WalletID: event.WalletID, IntentID: event.IntentID, Sandbox: event.Sandbox, Provider: event.Provider,
		ExternalID: &event.ExternalID, EventType: event.EventType, StatusDetail: event.StatusDetail, Payload: event.Payload,
	})
}

// Save writes an event with a delivery per endpoint, in the caller's
// transaction, so what happened and its event are saved together. Once it
// commits, pass the outbox to Send. An event saved before adds nothing.
func (e *Emitter) Save(ctx context.Context, outbox *Outbox, event models.WebhookEvent) error {
	created, err := e.create(ctx, event)
	if err == nil && created == nil {
		return nil
	}
	if err != nil {
		return Internal("save webhook event", err)
	}
	endpoints, err := e.DB.ListWebhookEndpointsByWallet(ctx, event.WalletID)
	if err != nil {
		return Internal("save webhook event", err)
	}
	for _, endpoint := range endpoints {
		if !endpoint.Wants(event.EventType) {
			continue
		}
		delivery, err := e.DB.CreateWebhookDelivery(ctx, sqlc.CreateWebhookDeliveryParams{
			EndpointID: endpoint.ID, EventID: created.ID, Status: models.WebhookDeliveryStatusPending,
		})
		if err != nil {
			return Internal("save webhook event", err)
		}
		outbox.deliveries = append(outbox.deliveries, delivery.ID)
	}
	about, ok := notices[event.EventType]
	if ok && !event.Sandbox && event.IntentID != nil {
		outbox.notices = append(outbox.notices, notify.WalletArgs{WalletID: event.WalletID, About: about, Reference: *event.IntentID})
	}
	if event.StatusDetail != nil && *event.StatusDetail == string(models.StatusDetailHighRisk) {
		alerts.Raise(ctx, alerts.HighRisk, slog.String("wallet_id", event.WalletID.String()), slog.Any("intent_id", event.IntentID))
	}
	return nil
}

// Send queues saved deliveries. One that couldn't be queued is found by
// webhook.redrive.
func (e *Emitter) Send(ctx context.Context, outbox *Outbox) {
	for _, id := range outbox.deliveries {
		err := e.Jobs.Enqueue(ctx, jobs.DeliverWebhookArgs{DeliveryID: id})
		if err != nil {
			telemetry.Log().ErrorContext(ctx, "webhook delivery: enqueue failed, left for redrive",
				slog.String("delivery_id", id.String()), telemetry.Err(err))
		}
	}
	for _, notice := range outbox.notices {
		notify.Enqueue(ctx, e.Jobs, notice)
	}
}

// SellerLost tells that a seller's account can't be reached any more: us in an
// alert, and the wallet's people.
func (e *Emitter) SellerLost(ctx context.Context, walletID, sellerID uuid.UUID, sandbox bool, attrs ...any) {
	if sandbox {
		return
	}
	alerts.Raise(ctx, alerts.SellerDisconnected, append(attrs, slog.String("seller_id", sellerID.String()))...)
	notify.Enqueue(ctx, e.Jobs, notify.WalletArgs{WalletID: walletID, About: models.NotificationSellerDisconnected, Reference: sellerID})
}

// Emit runs write and saves the event it returns in one transaction, and
// sends it.
func (e *Emitter) Emit(ctx context.Context, write func(ctx context.Context) (models.WebhookEvent, error)) error {
	var outbox Outbox
	err := e.Tx.WithinTx(ctx, func(ctx context.Context) error {
		event, err := write(ctx)
		if err != nil {
			return err
		}
		return e.Save(ctx, &outbox, event)
	})
	if err != nil {
		return err
	}
	e.Send(ctx, &outbox)
	return nil
}
