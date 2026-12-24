package models

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"
)

type WebhookEndpoint struct {
	ID       uuid.UUID `json:"id"`
	WalletID uuid.UUID `json:"wallet_id"`
	Name     string    `json:"name"`
	URL      string    `json:"url"`
	Secret   string    `json:"secret"`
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
	EndpointID uuid.UUID
	Name       *string
	URL        *string
	Paused     *bool
	EventTypes *[]string
}

type WebhookEvent struct {
	ID           uuid.UUID       `json:"id"`
	WalletID     uuid.UUID       `json:"wallet_id"`
	IntentID     *uuid.UUID      `json:"intent_id"` // nil when it's about a seller
	Sandbox      bool            `json:"sandbox"`
	Provider     string          `json:"provider"`
	ExternalID   string          `json:"external_id"`
	EventType    string          `json:"event_type"`
	StatusDetail *string         `json:"status_detail"`
	Payload      json.RawMessage `json:"payload"`
	ReceivedAt   time.Time       `json:"received_at"`
}

// WebhookEventTest is the event someone sends to try an endpoint.
const WebhookEventTest = "test"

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

type CreateWebhookEndpointInput struct {
	WalletID   uuid.UUID
	Name       string
	URL        string
	EventTypes *[]string
}
