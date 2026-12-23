package ports

import (
	"context"
	"payssage/models"
)

type OAuthProvider interface {
	// BuildAuthURL returns the provider consent URL using the configured callback URI.
	BuildAuthURL(state string) string
	ExchangeCode(ctx context.Context, code string) (models.ProviderCredentialData, error)
}
