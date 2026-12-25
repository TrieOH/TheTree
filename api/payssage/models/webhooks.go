package models

import (
	"github.com/TrieOH/ts/kit/values"

	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"
)

// @ A tenant webhook endpoint. `secret` is the HMAC key used to sign
// @ deliveries; verify the `X-Payssage-Signature` header with it.
type WebhookEndpoint struct {
	ID       uuid.UUID `json:"id"`
	WalletID uuid.UUID `json:"wallet_id"`
	Name     string    `json:"name"`
	URL      string    `json:"url"       validate:"url"`
	// @ HMAC-SHA256 signing key for delivery verification.
	Secret string `json:"secret"`
	// Paused keeps events waiting instead of sending them.
	Paused bool `json:"paused"`
	// EventTypes are the events it wants, like refund.failed or payment.*. None
	// means all.
	EventTypes []string  `json:"event_types"`
	CreatedAt  time.Time `json:"created_at"`
}

// Wants reports whether the endpoint asked for this type of event.
func (e *WebhookEndpoint) Wants(eventType string) bool {
	group, _, _ := strings.Cut(eventType, ".")
	return len(e.EventTypes) == 0 || slices.Contains(e.EventTypes, eventType) || slices.Contains(e.EventTypes, group+".*")
}

// UpdateWebhookEndpointInput changes only what is set.
type UpdateWebhookEndpointInput struct {
	EndpointID uuid.UUID   `json:"-"`
	Name       *string     `json:"name"   validate:"omitempty,min=1"`
	URL        *values.URL `json:"url"`
	Paused     *bool       `json:"paused"`
	// @ The events to send, like `refund.failed`, or `payment.*` for a whole group.
	// @ Left out or empty, all of them.
	EventTypes *[]string `json:"event_types" validate:"omitempty,max=50,dive,max=100" example:"[\"payment.*\", \"refund.failed\"]"`
}

// @ A normalized provider webhook event. `event_type` is normalized
// @ (e.g. `payment.succeeded`), `payload` is the raw provider payload
// @ as received, and `external_id` is the provider's own event id
// @ used for deduplication.
type WebhookEvent struct {
	ID       uuid.UUID `json:"id"`
	WalletID uuid.UUID `json:"wallet_id"`
	// @ Null when the event is about a seller.
	IntentID *uuid.UUID `json:"intent_id"` // nil when it's about a seller
	Sandbox  bool       `json:"sandbox"`
	Provider string     `json:"provider"`
	// @ Provider's own event/resource id.
	ExternalID string `json:"external_id"`
	// @ Normalized event type (e.g. `payment.succeeded`).
	EventType    string  `json:"event_type"`
	StatusDetail *string `json:"status_detail"`
	// @ Raw provider event payload. A payment's is emptied after 90 days.
	Payload    json.RawMessage `json:"payload"`
	ReceivedAt time.Time       `json:"received_at"`
}

// WebhookEventTest is the event someone sends to try an endpoint.
const WebhookEventTest = "test"

type WebhookDeliveryStatus string

const (
	WebhookDeliveryStatusPending   WebhookDeliveryStatus = "pending"
	WebhookDeliveryStatusDelivered WebhookDeliveryStatus = "delivered"
	WebhookDeliveryStatusFailed    WebhookDeliveryStatus = "failed"
)

// @ One delivery attempt chain for a webhook event to an endpoint.
// @ Retried up to 5 attempts; `attempts` counts them, `response_status`
// @ / `response_body` record the last response received from the
// @ endpoint.
type WebhookDelivery struct {
	ID         uuid.UUID             `json:"id"`
	EndpointID uuid.UUID             `json:"endpoint_id"`
	EventID    uuid.UUID             `json:"event_id"`
	Status     WebhookDeliveryStatus `json:"status"`
	// @ Number of attempts made so far (max 5).
	Attempts        int        `json:"attempts"`
	LastAttemptedAt *time.Time `json:"last_attempted_at"`
	// @ HTTP status received from the endpoint on the last attempt.
	ResponseStatus *int `json:"response_status"`
	// @ Response body received from the endpoint on the last attempt (truncated at 10
	// @ KB).
	ResponseBody *string    `json:"response_body"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    *time.Time `json:"updated_at"`
}

// ProviderNews is what a provider's webhook says: something about a payment,
// or that an account changed or disconnected from the app.
type ProviderNews struct {
	Payment     *Intent
	Payload     []byte // what to keep of the message, nil for all of it
	AccountGone string
	Account     *ProviderAccount // changed, like being able to sell
}

type ReceiveWebhookInput struct {
	App      AppKey
	Provider string // named by the address, for our own app
	Request  *http.Request
	RawBody  []byte
}

// UpdateDeliveryParams carries the fields written when updating a webhook
// delivery. Nullable fields are nil when a delivery failed before an attempt
// or without an HTTP response.
type UpdateDeliveryParams struct {
	ID              uuid.UUID
	Status          WebhookDeliveryStatus
	Attempts        int
	LastAttemptedAt *time.Time
	ResponseStatus  *int
	ResponseBody    *string
}

// @ Request body for webhook endpoint creation.
type CreateWebhookEndpointInput struct {
	WalletID uuid.UUID  `json:"-"`
	Name     string     `json:"name" validate:"required" example:"Payment events"`
	URL      values.URL `json:"url"  validate:"required" example:"https://app.example.com/webhooks/payments"`
	// @ The events to send, like `refund.failed`, or `payment.*` for a whole group.
	// @ Left out or empty, all of them.
	EventTypes *[]string `json:"event_types" validate:"omitempty,max=50,dive,max=100"`
}
