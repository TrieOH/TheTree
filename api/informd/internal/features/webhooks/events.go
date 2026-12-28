package webhooks

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/jobs"
	"Informd/models"

	"github.com/TrieOH/ts/kit/telemetry"
)

// Emitter tells apps what happened.
type Emitter struct {
	DB    *db.DB
	Queue *jobs.Queue
}

// Outbox is what was saved and still has to be sent, once the transaction is
// through.
type Outbox []uuid.UUID

// OfForm is an event about a form.
func OfForm(kind string, form *models.Form) models.WebhookEvent {
	return models.WebhookEvent{Type: kind, FormID: &form.ID}
}

// OfResponse is an event about a response. In an anonymous form it doesn't say
// which: the app could tell who answered by the moment it came.
func OfResponse(kind string, form *models.Form, responseID uuid.UUID, session *models.FormSession) models.WebhookEvent {
	event := OfForm(kind, form)
	if form.Settings.Anonymous {
		return event
	}
	event.ResponseID = &responseID
	if session != nil {
		event.SessionID = &session.ID
	}
	return event
}

// Save writes an event for every webhook that wants it, in the transaction of
// what happened: both are saved, or neither.
func (e *Emitter) Save(ctx context.Context, outbox *Outbox, event models.WebhookEvent) error {
	event.EventID, event.OccurredAt = uuid.New(), time.Now().UTC()
	body, err := json.Marshal(event)
	if err != nil {
		return err
	}
	saved, err := e.DB.SaveEvent(ctx, db.SaveEventParams{EventID: event.EventID, EventType: event.Type, Body: body, FormID: *event.FormID})
	*outbox = append(*outbox, saved...)
	return err
}

// Send queues what was saved. One that couldn't be is sent by webhooks.redrive.
func (e *Emitter) Send(ctx context.Context, outbox Outbox) {
	for _, id := range outbox {
		err := e.Queue.WebhookDeliver(ctx, models.WebhookDeliveryJob{DeliveryID: id})
		if err != nil {
			telemetry.Log().ErrorContext(ctx, "webhook delivery not queued, left for later", slog.String("delivery_id", id.String()), telemetry.Err(err))
		}
	}
}
