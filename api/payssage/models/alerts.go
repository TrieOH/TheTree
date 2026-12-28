package models

import (
	"context"

	"github.com/TrieOH/ts/kit/telemetry"
)

// Alert is something that needs a look from us, not from the clients. The alert
// rules in Grafana watch them.
type Alert string

const (
	// AlertCutMissing is a paid sale the provider didn't pay our cut of.
	AlertCutMissing Alert = "cut_missing"
	// AlertHighRisk is a card refused as high risk. One is normal, many at once
	// are not.
	AlertHighRisk Alert = "high_risk"
	// AlertProviderDown is a provider that didn't answer, or answered with an
	// error of its own.
	AlertProviderDown Alert = "provider_down"
	// AlertSellerDisconnected is a seller whose tokens stopped working.
	AlertSellerDisconnected Alert = "seller_disconnected"
	// AlertPaymentStuck is a payment still open after too long.
	AlertPaymentStuck Alert = "payment_stuck"
	// AlertOwnerGone is an organization whose owner closed their account.
	AlertOwnerGone Alert = "owner_gone"
)

// Raise reports it. attrs only go to the log.
func (a Alert) Raise(ctx context.Context, attrs ...any) {
	telemetry.Alert(ctx, "payssage", string(a), attrs...)
}
