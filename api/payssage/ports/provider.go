package ports

import (
	"context"
	"net/http"
	"payssage/models"
)

// Provider is one app at a payment provider.
type Provider interface {
	OAuthProvider
	PaymentAbstractionLayer
	WebhookProvider

	// CheckApp asks the provider if the app's ID and secret are right.
	CheckApp(ctx context.Context) error

	// Disconnect ends the seller's connection at the provider.
	Disconnect(ctx context.Context, seller *models.Seller) error
}

type WebhookProvider interface {
	// VerifySignature verifies the inbound webhook's authenticity. Must be
	// called before Parse.
	VerifySignature(ctx context.Context, r *http.Request, rawBody []byte) error

	// Parse finds what an already-verified webhook is about.
	// Providers with thin payloads (like MercadoPago) fetch full state from the
	// provider API. The caller saves the intent, with Settle.
	Parse(ctx context.Context, r *http.Request, rawBody []byte) (*models.ProviderNews, error)
}

type OAuthProvider interface {
	// BuildAuthURL returns the provider consent URL using the configured callback URI.
	BuildAuthURL(state string) string
	ExchangeCode(ctx context.Context, code string) (models.ProviderCredentialData, error)
}
