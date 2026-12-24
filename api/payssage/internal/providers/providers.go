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

// Side is a provider as one side of a wallet uses it: for real, or in
// sandbox. The two never share an address or a credential.
type Side struct {
	Name    AvailableProviders
	Sandbox bool
}

// PaymentProviders maps each side of a provider to its adapters.
type PaymentProviders struct {
	OAuth    map[Side]ports.OAuthProvider
	Payments map[Side]ports.PaymentAbstractionLayer
	Webhooks map[Side]ports.WebhookProvider
}
