// Package apps finds the provider app a payment goes through: the client's
// own (a collector), or ours for wallets that don't have one.
package apps

import (
	"context"
	"errors"

	"payssage/errs"
	"payssage/internal/seal"
	"payssage/models"
	"payssage/ports"

	"github.com/TrieOH/ts/kit/database"
)

const (
	MercadoPago = "mercadopago"
	Stripe      = "stripe"
)

type Apps struct {
	Collectors ports.CollectorRepo
	Vault      *seal.Vault

	// Providers build an app's provider, by name.
	Providers map[string]func(models.ProviderApp) ports.Provider
	// Sandbox is the app on our fake MercadoPago. It needs no collector.
	Sandbox models.ProviderApp

	// Platform is Payssage's own app, from the settings. Its key has no
	// collector.
	Platform models.ProviderApp
}

// ForWallet is the app a wallet's new payments and sellers use, on the side it
// is on. A wallet without a collector uses Payssage's, and own is false: the
// provider would pay its cut to Payssage, so it can't have one.
func (a *Apps) ForWallet(ctx context.Context, wallet *models.Wallet) (app models.ProviderApp, own bool, err error) {
	collector, err := a.Collectors.GetEnabled(ctx, wallet.ID)
	none := errors.Is(err, database.ErrNotFound)
	if wallet.Sandbox && (none || (err == nil && collector.Provider == MercadoPago)) {
		return a.Sandbox, true, nil
	}
	if none {
		app, err = a.platform()
		return app, false, err
	}
	if err != nil {
		return app, false, err
	}
	app, err = a.open(collector, wallet.Sandbox)
	return app, true, err
}

// ForPayment is the app a payment was made through, whatever the wallet uses
// now.
func (a *Apps) ForPayment(ctx context.Context, intent *models.Intent) (models.ProviderApp, error) {
	return a.ByKey(ctx, models.AppKey{Sandbox: intent.Sandbox, CollectorID: intent.CollectorID})
}

func (a *Apps) ByKey(ctx context.Context, key models.AppKey) (models.ProviderApp, error) {
	if key.CollectorID == nil {
		if key.Sandbox {
			return a.Sandbox, nil
		}
		return a.platform()
	}
	collector, err := a.Collectors.GetByID(ctx, *key.CollectorID)
	if err != nil {
		return models.ProviderApp{}, err
	}
	return a.open(collector, key.Sandbox)
}

// Provider is the app's provider, ready to use.
func (a *Apps) Provider(app models.ProviderApp) (ports.Provider, error) { //nolint:ireturn // providers are chosen by name
	build, ok := a.Providers[app.Provider]
	if !ok {
		return nil, &errs.UnsupportedProviderError{Provider: app.Provider}
	}
	return build(app), nil
}

func (a *Apps) open(collector *models.Collector, sandbox bool) (models.ProviderApp, error) {
	app := models.ProviderApp{
		Sandbox: sandbox, CollectorID: &collector.ID, Provider: collector.Provider, ClientID: collector.ClientID, PublicKey: collector.PublicKey,
	}
	secrets := collector.Secrets
	if sandbox {
		if collector.SandboxSecrets == nil {
			return app, errs.ErrSandboxKeysNeeded
		}
		app.ClientID, app.PublicKey, secrets = collector.SandboxClientID, collector.SandboxPublicKey, *collector.SandboxSecrets
	}
	return app, a.Vault.Open(secrets, &app.CollectorSecrets)
}

// Shared is the app of connections without a collector.
func (a *Apps) Shared(sandbox bool) models.ProviderApp {
	if sandbox {
		return a.Sandbox
	}
	return a.Platform
}

func (a *Apps) platform() (models.ProviderApp, error) {
	if a.Platform.ClientID == "" {
		return models.ProviderApp{}, errs.ErrCollectorNeeded
	}
	return a.Platform, nil
}
