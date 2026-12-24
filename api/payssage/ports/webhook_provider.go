package ports

import (
	"context"
	"net/http"
	"payssage/models"
)

type WebhookProvider interface {
	// VerifySignature verifies the inbound webhook's authenticity. Must be
	// called before Parse.
	VerifySignature(ctx context.Context, r *http.Request, rawBody []byte) error

	// Parse resolves an already-verified webhook into a normalized event.
	// Providers with thin payloads (like MercadoPago) fetch full state from the
	// provider API and persist the updated Intent before returning.
	Parse(ctx context.Context, r *http.Request, rawBody []byte) (*models.WebhookParseResult, error)
}
