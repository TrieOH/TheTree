package webhook_deliveries

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"payssage/gen/db"
	"payssage/models"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

// redriveEvery is how often lost deliveries are looked for. That is a rare
// failure, so it's often enough to bound the delay without keeping the
// container awake.
const redriveEvery = 6 * time.Hour

func (o *Operations) Jobs() jobs.List {
	return jobs.List{
		jobs.On("webhook.deliver", o.Deliver, jobs.GiveUp(o.Fail)),
		jobs.Every(redriveEvery, "webhook.redrive", o.Redrive),
	}
}

// webhookEnvelope is the delivery body sent to tenant endpoints (D2): the
// correlation key is the Payssage intent id — never a provider-specific id.
// EventID is the same on every try and every endpoint, so an app can skip
// repeats. OrderID and GroupID are the app's own IDs for the payment. Sandbox is always
// sent: true means no money moved, so the app must not hand anything out.
// Late is a payment that got through after its deadline.
// `payload` carries the raw provider event payload. The signature covers the
// envelope bytes, not the inner payload. `status_detail` is the normalized
// outcome detail (models.IntentStatusDetail, e.g. "high_risk") when the
// event failed/rejected — omitted otherwise.
type webhookEnvelope struct {
	EventID      uuid.UUID       `json:"event_id"`
	IntentID     *uuid.UUID      `json:"intent_id"`
	OrderID      *string         `json:"order_id"`
	GroupID      *string         `json:"group_id"`
	Sandbox      bool            `json:"sandbox"`
	Late         bool            `json:"late,omitempty"`
	WalletID     uuid.UUID       `json:"wallet_id"`
	Provider     string          `json:"provider"`
	ExternalID   string          `json:"external_id"`
	EventType    string          `json:"event_type"`
	StatusDetail *string         `json:"status_detail,omitempty"`
	Payload      json.RawMessage `json:"payload"`
}

func buildEnvelope(event *models.WebhookEvent, intent *models.Intent) ([]byte, error) {
	envelope := webhookEnvelope{
		EventID:      event.ID,
		IntentID:     event.IntentID,
		Sandbox:      event.Sandbox,
		WalletID:     event.WalletID,
		Provider:     event.Provider,
		ExternalID:   event.ExternalID,
		EventType:    event.EventType,
		StatusDetail: event.StatusDetail,
		Payload:      event.Payload,
	}
	if intent != nil {
		envelope.OrderID, envelope.GroupID, envelope.Late = intent.ExternalID, intent.GroupID, intent.Late
	}
	return json.Marshal(envelope)
}

// Deliver POSTs one delivery to its tenant endpoint. Failed attempts are
// recorded and returned so the job retries; once retries run out, Fail
// marks the delivery failed. Duplicate or stale jobs are no-ops.
func (o *Operations) Deliver(ctx context.Context, args models.WebhookDeliveryJob) error {
	delivery, err := o.DB.GetWebhookDeliveryByID(ctx, args.DeliveryID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			telemetry.Log().ErrorContext(ctx, "webhook delivery: delivery not found", slog.String("delivery_id", args.DeliveryID.String()), telemetry.Err(err))
			return nil
		}
		return err
	}

	if delivery.Status != models.WebhookDeliveryStatusPending {
		return nil
	}

	event, err := o.DB.GetWebhookEventByID(ctx, delivery.EventID)
	if err != nil {
		if !errors.Is(err, database.ErrNotFound) {
			return err
		}
		o.giveUp(ctx, delivery, 0, "", fmt.Sprintf("event not found: %v", err))
		return nil
	}

	endpoint, err := o.DB.GetWebhookEndpointByID(ctx, delivery.EndpointID)
	if err != nil {
		if !errors.Is(err, database.ErrNotFound) {
			return err
		}
		o.giveUp(ctx, delivery, 0, "", fmt.Sprintf("endpoint not found: %v", err))
		return nil
	}

	if endpoint.Paused && event.EventType != models.WebhookEventTest {
		return nil // it waits, and is sent when the endpoint is back on
	}

	var intent *models.Intent
	if event.IntentID != nil {
		intent, err = o.DB.GetIntentByID(ctx, *event.IntentID)
		if err != nil {
			return err // an event can't outlive its intent, so this is the database
		}
	}

	envelope, err := buildEnvelope(event, intent)
	if err != nil {
		o.giveUp(ctx, delivery, 0, "", fmt.Sprintf("build envelope: %v", err))
		return nil
	}

	signature := signPayload(endpoint.Secret, envelope)

	resp, reqErr := o.HTTPClient.R().
		SetContext(ctx).
		SetHeader("Content-Type", "application/json").
		SetHeader("X-Payssage-Signature", signature).
		SetHeader("X-Payssage-Event-Type", event.EventType).
		SetBody(envelope).
		Post(endpoint.URL)

	attempts := delivery.Attempts + 1
	now := time.Now()

	if reqErr != nil {
		return o.recordAttempt(ctx, delivery, attempts, now, 0, reqErr.Error())
	}

	responseBody := truncateResponseBody(resp.String())

	if resp.IsStatusSuccess() {
		return o.recordSuccess(ctx, delivery, attempts, now, resp.StatusCode(), responseBody)
	}

	return o.recordAttempt(ctx, delivery, attempts, now, resp.StatusCode(), responseBody)
}

func (o *Operations) recordSuccess(
	ctx context.Context,
	delivery *models.WebhookDelivery,
	attempts int,
	attemptedAt time.Time,
	responseStatus int,
	responseBody string,
) error {
	_, err := o.DB.UpdateWebhookDelivery(ctx, db.UpdateWebhookDeliveryParams{
		ID:              delivery.ID,
		Status:          models.WebhookDeliveryStatusDelivered,
		Attempts:        attempts,
		LastAttemptedAt: &attemptedAt,
		ResponseStatus:  &responseStatus,
		ResponseBody:    &responseBody,
	})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "webhook delivery: failed to record success", slog.String("delivery_id", delivery.ID.String()), telemetry.Err(err))
		return err
	}
	return nil
}

// recordAttempt records a failed attempt and returns an error, so the job
// is retried. The delivery stays pending: when the retries run out, Fail
// marks it failed.
func (o *Operations) recordAttempt(
	ctx context.Context,
	delivery *models.WebhookDelivery,
	attempts int,
	attemptedAt time.Time,
	responseStatus int,
	responseBody string,
) error {
	var respStatusPtr *int
	if responseStatus != 0 {
		respStatusPtr = &responseStatus
	}

	_, updateErr := o.DB.UpdateWebhookDelivery(ctx, db.UpdateWebhookDeliveryParams{
		ID:              delivery.ID,
		Status:          models.WebhookDeliveryStatusPending,
		Attempts:        attempts,
		LastAttemptedAt: &attemptedAt,
		ResponseStatus:  respStatusPtr,
		ResponseBody:    &responseBody,
	})
	if updateErr != nil {
		telemetry.Log().ErrorContext(ctx, "webhook delivery: failed to record attempt", slog.String("delivery_id", delivery.ID.String()), telemetry.Err(updateErr))
	}

	return fmt.Errorf("webhook delivery attempt %d failed: status %d", attempts, responseStatus)
}

// giveUp marks a delivery failed immediately for non-retryable errors.
func (o *Operations) giveUp(ctx context.Context, delivery *models.WebhookDelivery, responseStatus int, responseBody, reason string) {
	telemetry.Log().ErrorContext(ctx, "webhook delivery: giving up", slog.String("delivery_id", delivery.ID.String()), slog.String("reason", reason))
	_, _ = o.DB.UpdateWebhookDelivery(ctx, db.UpdateWebhookDeliveryParams{
		ID:              delivery.ID,
		Status:          models.WebhookDeliveryStatusFailed,
		Attempts:        delivery.Attempts + 1,
		LastAttemptedAt: new(time.Now()),
		ResponseBody:    &responseBody,
		ResponseStatus:  &responseStatus,
	})
}

func signPayload(secret string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

func truncateResponseBody(body string) string {
	const maxLen = 10000
	if len(body) > maxLen {
		return body[:maxLen]
	}
	return body
}
