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

	Capabilities() models.ProviderCapabilities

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
	// StartConnect returns the provider's page to send the seller to. When the
	// provider makes the seller's account first, it returns that too, to be
	// saved before they go.
	StartConnect(ctx context.Context, start models.ConnectStart) (page string, made *models.ProviderAccount, err error)
	// FinishConnect reads the account once the seller is back, from the code
	// in the address or from the account made at the start.
	FinishConnect(ctx context.Context, code, accountID string) (*models.ProviderAccount, error)
}
