package models

import (
	"encoding/json"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/patch"
)

// Collector is a client's own app at a provider. The provider pays the
// wallet's cut to the app's owner, so sellers have to connect through it.
// @ A client's own app at a provider. Its secrets are never shown.
type Collector struct {
	ID        uuid.UUID       `json:"id"`
	WalletID  uuid.UUID       `json:"wallet_id"`
	Provider  string          `json:"provider"`
	Name      string          `json:"name"`
	ClientID  string          `json:"client_id"`
	Secrets   json.RawMessage `json:"-"`          // sealed CollectorSecrets
	PublicKey string          `json:"public_key"` // for the app's card form
	// The sandbox ones are a provider's own test mode. MercadoPago needs none.
	SandboxClientID  string           `json:"sandbox_client_id"`
	SandboxPublicKey string           `json:"sandbox_public_key"`
	SandboxSecrets   *json.RawMessage `json:"-"`
	// @ Whether new payments go through it. One per wallet.
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"created_at"`
	// RedirectURL and WebhookURL are what to copy into the provider's app.
	// @ The redirect address to set in the app, on the provider's site.
	RedirectURL string `db:",optional" json:"redirect_url"`
	// @ The webhook address to set in the app, on the provider's site.
	WebhookURL string `db:",optional" json:"webhook_url"`
	// @ The same for the provider's test mode. Empty without sandbox keys.
	SandboxWebhookURL string `db:",optional" json:"sandbox_webhook_url"`
}

type CollectorSecrets struct {
	ClientSecret  string `json:"client_secret"`
	WebhookSecret string `json:"webhook_secret"`
}

type CreateCollectorInput struct {
	WalletID uuid.UUID `json:"-"`
	// @ `mercadopago` or `stripe`. On Stripe `client_id` is your platform's `ca_...`,
	// @ and `client_secret` its secret key.
	Provider     string `json:"provider"      validate:"required"         example:"mercadopago"`
	Name         string `json:"name"          validate:"required,max=100" example:"My shop's app"`
	ClientID     string `json:"client_id"     validate:"required,max=200" example:"1234567890123456"`
	ClientSecret string `json:"client_secret" validate:"required,max=500" example:"the app's client secret"`
	// @ What the provider signs its webhooks with.
	WebhookSecret string `json:"webhook_secret" validate:"required,max=500" example:"the app's webhook secret"`
	// @ The app's public key, for card forms. Stripe needs it; MercadoPago gives one
	// @ per seller.
	PublicKey *string        `json:"public_key" validate:"omitempty,max=500"`
	Sandbox   *CollectorKeys `json:"sandbox"`
}

// CollectorKeys are an app's keys for the provider's own test mode.
// @ The app's keys for the provider's own test mode, which sandbox
// @ wallets use. Stripe needs them. MercadoPago doesn't.
type CollectorKeys struct {
	ClientID      string `json:"client_id"            validate:"required,max=200"`
	ClientSecret  string `json:"client_secret"        validate:"required,max=500"`
	WebhookSecret string `json:"webhook_secret"       validate:"required,max=500"`
	PublicKey     string `json:"public_key,omitempty" validate:"max=500"`
}

// UpdateCollectorInput changes only what is set.
type UpdateCollectorInput struct {
	CollectorID   uuid.UUID           `json:"-"`
	Name          *string             `json:"name"                validate:"omitempty,min=1,max=100"`
	ClientSecret  *string             `json:"client_secret"       validate:"omitempty,min=1,max=500" example:"the app's new client secret"`
	WebhookSecret *string             `json:"webhook_secret"      validate:"omitempty,min=1,max=500"`
	PublicKey     patch.Field[string] `json:"public_key,omitzero" validate:"omitempty,max=500"`
	Sandbox       *CollectorKeys      `json:"sandbox"`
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

// Is compares the keys, and not the pointers in them.
func (k AppKey) Is(other AppKey) bool {
	same := k.CollectorID == other.CollectorID || (k.CollectorID != nil && other.CollectorID != nil && *k.CollectorID == *other.CollectorID)
	return same && k.Sandbox == other.Sandbox
}

// ProviderApp is an app with what's needed to act as it.
type ProviderApp struct {
	AppKey
	CollectorSecrets

	Provider  string
	ClientID  string
	PublicKey string
}
