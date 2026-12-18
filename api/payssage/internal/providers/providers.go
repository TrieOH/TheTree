package providers

import (
	"context"

	"payssage/errs"
	"payssage/ports"

	"github.com/TrieOH/ts/kit/telemetry"

	"go.opentelemetry.io/otel/attribute"
)

// AttrProvider is the span attribute naming the payment provider a
// request is about.
const AttrProvider = "payssage.provider"

type AvailableProviders string

const (
	MercadoPagoProvider AvailableProviders = "mercadopago"
)

func (a AvailableProviders) String() string {
	return string(a)
}

// FromString parses a provider name. Every path that reaches a provider
// parses its name here first, so it also records it on the span in ctx.
func FromString(ctx context.Context, s string) (AvailableProviders, error) {
	telemetry.Annotate(ctx, attribute.String(AttrProvider, s))
	switch s {
	case "mercadopago":
		return MercadoPagoProvider, nil
	default:
		return "", &errs.UnsupportedProviderError{Provider: s}
	}
}

// PaymentProviders is the registry of provider adapters by provider name.
// Built once at boot (internal/app) and passed to the services that call a
// provider — there is no package-level instance.
type PaymentProviders struct {
	OAuth    map[AvailableProviders]ports.OAuthProvider
	Payments map[AvailableProviders]ports.PaymentAbstractionLayer
	Webhooks map[AvailableProviders]ports.WebhookProvider
}
