package models

import (
	"encoding/json"
	"time"
	"uuid"
)

// Collector is a client's own app at a provider. The provider pays the
// wallet's cut to the app's owner, so sellers have to connect through it.
type Collector struct {
	ID        uuid.UUID       `json:"id"`
	WalletID  uuid.UUID       `json:"wallet_id"`
	Provider  string          `json:"provider"`
	Name      string          `json:"name"`
	ClientID  string          `json:"client_id"`
	Secrets   json.RawMessage `json:"-"` // sealed CollectorSecrets
	Enabled   bool            `json:"enabled"`
	CreatedAt time.Time       `json:"created_at"`
	// RedirectURL and WebhookURL are what to copy into the provider's app.
	RedirectURL string `json:"redirect_url"`
	WebhookURL  string `json:"webhook_url"`
}

type CollectorSecrets struct {
	ClientSecret  string `json:"client_secret"`
	WebhookSecret string `json:"webhook_secret"`
}

type CreateCollectorInput struct {
	WalletID      uuid.UUID
	Provider      string
	Name          string
	ClientID      string
	ClientSecret  string
	WebhookSecret string
}

// UpdateCollectorInput changes only what is set.
type UpdateCollectorInput struct {
	CollectorID   uuid.UUID
	Name          *string
	ClientSecret  *string
	WebhookSecret *string
}

// CollectorSwitch is what enabling a collector would do.
type CollectorSwitch struct {
	OpenPayments       int64       `json:"open_payments"`
	SellersToReconnect []uuid.UUID `json:"sellers_to_reconnect"`
}

// AppKey names the app a seller is connected to: a collector's, on one side.
// The fake provider of the sandbox has no collector.
type AppKey struct {
	Sandbox     bool
	CollectorID *uuid.UUID
}

// ProviderApp is an app with what's needed to act as it.
type ProviderApp struct {
	AppKey
	CollectorSecrets

	Provider string
	ClientID string
}
