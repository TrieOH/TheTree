// Package alerts tells us, not the clients, that something needs a look. Each
// one is an error log and a count by kind, which the alert rules in Grafana
// watch.
package alerts

import (
	"context"
	"log/slog"

	"github.com/TrieOH/ts/kit/telemetry"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

type Kind string

const (
	// CutMissing is a paid sale the provider didn't pay our cut of.
	CutMissing Kind = "cut_missing"
	// HighRisk is a card refused as high risk. One is normal, many at once
	// are not.
	HighRisk Kind = "high_risk"
	// ProviderDown is a provider that didn't answer, or answered with an
	// error of its own.
	ProviderDown Kind = "provider_down"
	// SellerDisconnected is a seller whose tokens stopped working.
	SellerDisconnected Kind = "seller_disconnected"
	// PaymentStuck is a payment still open after too long.
	PaymentStuck Kind = "payment_stuck"
	// OwnerGone is an organization whose owner closed their account.
	OwnerGone Kind = "owner_gone"
)

// Raise reports kind. attrs only go to the log.
func Raise(ctx context.Context, kind Kind, attrs ...any) {
	telemetry.Log().ErrorContext(ctx, "payssage alert", append([]any{slog.String("alert", string(kind))}, attrs...)...)
	// The meter is looked up each time: it is a no-op until telemetry starts.
	counter, err := otel.Meter("payssage").Int64Counter("payssage_alerts_total",
		metric.WithDescription("Things that need a look, by kind."))
	if err == nil {
		counter.Add(ctx, 1, metric.WithAttributes(attribute.String("kind", string(kind))))
	}
}
