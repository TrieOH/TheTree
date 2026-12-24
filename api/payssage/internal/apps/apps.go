// Package apps finds the provider app a payment goes through: the client's
// own (a collector), or ours for wallets that don't have one.
package apps

import (
	"context"
	"errors"
	"uuid"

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
	Tx         database.TxRunner

	// Providers build an app's provider, by name.
	Providers map[string]func(models.ProviderApp) ports.Provider
	// Sandbox is the app on our fake MercadoPago. It needs no collector.
	Sandbox models.ProviderApp

	// Ours is the app from before collectors, still in the settings. The first
	// time it's needed it becomes the collector of our own wallet, and then
	// the settings can go.
	Ours     models.ProviderApp
	OurOwner uuid.UUID // our own wallet
}

// ForWallet is the app a wallet's new payments and sellers use, on the side it
// is on. A wallet without a collector uses ours, and own is false: the
// provider would pay its cut to us, so it can't have one.
func (a *Apps) ForWallet(ctx context.Context, wallet *models.Wallet) (app models.ProviderApp, own bool, err error) {
	collector, err := a.Collectors.GetEnabled(ctx, wallet.ID)
	none := errors.Is(err, database.ErrNotFound)
	if wallet.Sandbox && (none || (err == nil && collector.Provider == MercadoPago)) {
		return a.Sandbox, true, nil
	}
	if none {
		collector, err = a.ours(ctx)
	}
	if err != nil {
		return app, false, err
	}
	app, err = a.open(collector, wallet.Sandbox)
	return app, collector.WalletID == wallet.ID, err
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
		collector, err := a.ours(ctx)
		if err != nil {
			return models.ProviderApp{}, err
		}
		return a.open(collector, false)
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

// ours is the collector of our own wallet.
func (a *Apps) ours(ctx context.Context) (*models.Collector, error) {
	collector, err := a.Collectors.GetEnabled(ctx, a.OurOwner)
	if !errors.Is(err, database.ErrNotFound) {
		return collector, err
	}
	if a.Ours.ClientID == "" || a.OurOwner == uuid.Nil() {
		return nil, errs.ErrCollectorNeeded
	}
	secrets, err := a.Vault.Seal(a.Ours.CollectorSecrets)
	if err != nil {
		return nil, err
	}
	err = a.Tx.WithinTx(ctx, func(ctx context.Context) error {
		created, err := a.Collectors.Create(ctx, models.Collector{
			WalletID: a.OurOwner, Provider: a.Ours.Provider, Name: "TrieOH", ClientID: a.Ours.ClientID, Secrets: secrets,
		})
		if err != nil {
			return err
		}
		collector, err = a.Collectors.Enable(ctx, *created)
		if err != nil {
			return err
		}
		return a.Collectors.Adopt(ctx, created.ID)
	})
	if errors.Is(err, database.ErrUniqueViolation) {
		return a.Collectors.GetEnabled(ctx, a.OurOwner) // another request did it first
	}
	if err != nil {
		return nil, errors.New("save our own collector: " + err.Error()) // nothing a caller can act on
	}
	return collector, nil
}
