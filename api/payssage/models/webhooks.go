package models

import (
	"encoding/json"
	"net/http"
	"time"
	"uuid"
)

type WebhookEndpoint struct {
	ID        uuid.UUID `json:"id"`
	WalletID  uuid.UUID `json:"wallet_id"`
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	Secret    string    `json:"secret"`
	CreatedAt time.Time `json:"created_at"`
}

type WebhookEvent struct {
	ID           uuid.UUID       `json:"id"`
	WalletID     uuid.UUID       `json:"wallet_id"`
	IntentID     uuid.UUID       `json:"intent_id"`
	Provider     string          `json:"provider"`
	ExternalID   string          `json:"external_id"`
	EventType    string          `json:"event_type"`
	StatusDetail *string         `json:"status_detail"`
	Payload      json.RawMessage `json:"payload"`
	ReceivedAt   time.Time       `json:"received_at"`
}

type WebhookDeliveryStatus string

const (
	WebhookDeliveryStatusPending   WebhookDeliveryStatus = "pending"
	WebhookDeliveryStatusDelivered WebhookDeliveryStatus = "delivered"
	WebhookDeliveryStatusFailed    WebhookDeliveryStatus = "failed"
)

type WebhookDelivery struct {
	ID              uuid.UUID             `json:"id"`
	EndpointID      uuid.UUID             `json:"endpoint_id"`
	EventID         uuid.UUID             `json:"event_id"`
	Status          WebhookDeliveryStatus `json:"status"`
	Attempts        int                   `json:"attempts"`
	LastAttemptedAt *time.Time            `json:"last_attempted_at"`
	ResponseStatus  *int                  `json:"response_status"`
	ResponseBody    *string               `json:"response_body"`
	CreatedAt       time.Time             `json:"created_at"`
	UpdatedAt       *time.Time            `json:"updated_at"`
}

// WebhookParseResult carries the normalized event returned by a webhook
// provider: EventType is normalized (e.g. "payment.succeeded"), ExternalID is
// the provider's event/resource ID used to deduplicate webhook_events, and
// StatusDetail is a normalized IntentStatusDetail when applicable.
type WebhookParseResult struct {
	WalletID     uuid.UUID
	IntentID     uuid.UUID
	EventType    string
	ExternalID   string
	StatusDetail *string
}

type ReceiveWebhookInput struct {
	Provider string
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

type CreateWebhookEndpointInput struct {
	WalletID uuid.UUID
	Name     string
	URL      string
}
