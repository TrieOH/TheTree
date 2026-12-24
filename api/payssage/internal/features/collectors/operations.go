package collectors

import (
	"context"
	"encoding/json"
	"payssage/errs"
	"payssage/internal/apps"
	"payssage/internal/audit"
	"payssage/internal/authz"
	"payssage/internal/seal"
	"payssage/internal/sqlc"
	"payssage/models"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

type Deps struct {
	DB    *sqlc.DB
	Authz *authz.Service
	Apps  *apps.Apps
	Vault *seal.Vault
	Tx    database.TxRunner
	Audit *audit.Log
	// APIURL is where providers send webhooks, and RedirectURLs where they
	// send a seller back to, by provider.
	APIURL       string
	RedirectURLs map[string]string
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// CreateCollector saves a client's own provider app, once the provider says
// its credentials are right. The wallet's first one is turned on.
func (o *Operations) CreateCollector(ctx context.Context, in models.CreateCollectorInput) (*models.Collector, error) {
	_, err := o.Authz.Wallet(ctx, in.WalletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	collector := models.Collector{WalletID: in.WalletID, Provider: in.Provider, Name: in.Name, ClientID: in.ClientID}
	if in.PublicKey != nil {
		collector.PublicKey = *in.PublicKey
	}
	err = o.seal(ctx, &collector, models.CollectorSecrets{ClientSecret: in.ClientSecret, WebhookSecret: in.WebhookSecret})
	if err == nil {
		err = o.sealSandbox(ctx, &collector, in.Sandbox)
	}
	if err != nil {
		return nil, err
	}
	event := audit.Event{Action: models.AuditCollectorCreated, WalletID: &in.WalletID, After: audit.Fields{"name": in.Name, "provider": in.Provider}}
	var saved *models.Collector
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		existing, err := o.DB.ListCollectorsByWallet(ctx, in.WalletID)
		if err != nil {
			return err
		}
		saved, err = o.DB.CreateCollector(ctx, sqlc.CreateCollectorParams{
			WalletID: collector.WalletID, Provider: collector.Provider, Name: collector.Name, ClientID: collector.ClientID,
			Secrets: collector.Secrets, PublicKey: collector.PublicKey,
			SandboxClientID: collector.SandboxClientID, SandboxPublicKey: collector.SandboxPublicKey, SandboxSecrets: collector.SandboxSecrets,
		})
		if err != nil {
			return err
		}
		event.Target = &saved.ID
		if len(existing) > 0 {
			return o.Audit.Record(ctx, event)
		}
		saved, err = o.enable(ctx, saved)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, event)
	})
	o.Audit.FailedIf(ctx, err, event)
	if err != nil {
		return nil, err
	}
	return o.withURLs(saved), nil
}

// seal checks the app at the provider and encrypts its secrets.
func (o *Operations) seal(ctx context.Context, collector *models.Collector, secrets models.CollectorSecrets) (err error) {
	collector.Secrets, err = o.checked(ctx, models.ProviderApp{Provider: collector.Provider, ClientID: collector.ClientID, CollectorSecrets: secrets})
	return err
}

// sealSandbox is seal for the keys of the provider's own test mode.
func (o *Operations) sealSandbox(ctx context.Context, collector *models.Collector, keys *models.CollectorKeys) error {
	if keys == nil {
		return nil
	}
	sealed, err := o.checked(ctx, models.ProviderApp{
		Sandbox: true, Provider: collector.Provider, ClientID: keys.ClientID, ClientSecret: keys.ClientSecret, WebhookSecret: keys.WebhookSecret,
	})
	collector.SandboxClientID, collector.SandboxPublicKey, collector.SandboxSecrets = keys.ClientID, keys.PublicKey, &sealed
	return err
}

func (o *Operations) checked(ctx context.Context, app models.ProviderApp) (json.RawMessage, error) {
	provider, err := o.Apps.Provider(app)
	if err != nil {
		return nil, err
	}
	err = provider.CheckApp(ctx)
	if err != nil {
		return nil, err
	}
	return o.Vault.Seal(app.CollectorSecrets)
}

func (o *Operations) ListCollectors(ctx context.Context, walletID uuid.UUID) ([]models.Collector, error) {
	_, err := o.Authz.Wallet(ctx, walletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	list, err := o.DB.ListCollectorsByWallet(ctx, walletID)
	if err != nil {
		return nil, err
	}
	for i := range list {
		o.withURLs(&list[i])
	}
	return list, nil
}

// UpdateCollector renames a collector or replaces its secrets. Its sellers
// stay connected, because the app is the same.
func (o *Operations) UpdateCollector(ctx context.Context, in models.UpdateCollectorInput) (*models.Collector, error) {
	collector, err := o.managed(ctx, in.CollectorID)
	if err != nil {
		return nil, err
	}
	if in.Name != nil {
		collector.Name = *in.Name
	}
	if in.ClientSecret != nil || in.WebhookSecret != nil {
		var secrets models.CollectorSecrets
		err = o.Vault.Open(collector.Secrets, &secrets)
		if err != nil {
			return nil, err
		}
		if in.ClientSecret != nil {
			secrets.ClientSecret = *in.ClientSecret
		}
		if in.WebhookSecret != nil {
			secrets.WebhookSecret = *in.WebhookSecret
		}
		err = o.seal(ctx, collector, secrets)
		if err != nil {
			return nil, err
		}
	}
	if in.PublicKey != nil {
		collector.PublicKey = *in.PublicKey
	}
	err = o.sealSandbox(ctx, collector, in.Sandbox)
	if err != nil {
		return nil, err
	}
	event := audit.Event{Action: models.AuditCollectorChanged, WalletID: &collector.WalletID, Target: &collector.ID, After: audit.Fields{"name": collector.Name}}
	if in.ClientSecret != nil || in.WebhookSecret != nil || in.Sandbox != nil {
		event.After["secrets"] = true // that they changed, and nothing about them
	}
	var saved *models.Collector
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		saved, err = o.DB.UpdateCollector(ctx, sqlc.UpdateCollectorParams{
			ID: collector.ID, Name: collector.Name, Secrets: collector.Secrets, PublicKey: collector.PublicKey,
			SandboxClientID: collector.SandboxClientID, SandboxPublicKey: collector.SandboxPublicKey, SandboxSecrets: collector.SandboxSecrets,
		})
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, event)
	})
	o.Audit.FailedIf(ctx, err, event)
	if err != nil {
		return nil, err
	}
	return o.withURLs(saved), nil
}

// PreviewCollector says who has to connect again if this collector is turned
// on, before anyone does it.
func (o *Operations) PreviewCollector(ctx context.Context, collectorID uuid.UUID) (*models.CollectorSwitch, error) {
	collector, err := o.managed(ctx, collectorID)
	if err != nil {
		return nil, err
	}
	open, err := o.DB.CountOpenIntents(ctx, collector.WalletID)
	if err != nil {
		return nil, err
	}
	sellers, err := o.DB.ListSellersByWallet(ctx, sqlc.ListSellersByWalletParams{WalletID: collector.WalletID, CollectorID: &collector.ID})
	if err != nil {
		return nil, err
	}
	preview := models.CollectorSwitch{OpenPayments: open, SellersToReconnect: []uuid.UUID{}}
	for _, seller := range sellers {
		if !seller.Connected {
			preview.SellersToReconnect = append(preview.SellersToReconnect, seller.ID)
		}
	}
	return &preview, nil
}

// EnableCollector makes new payments go through this collector. Payments
// already made finish, and are refunded, through the one they started with.
func (o *Operations) EnableCollector(ctx context.Context, collectorID uuid.UUID) (*models.Collector, error) {
	collector, err := o.managed(ctx, collectorID)
	if err != nil {
		return nil, err
	}
	event := audit.Event{Action: models.AuditCollectorEnabled, WalletID: &collector.WalletID, Target: &collector.ID}
	var enabled *models.Collector
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		enabled, err = o.enable(ctx, collector)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, event)
	})
	o.Audit.FailedIf(ctx, err, event)
	if err != nil {
		return nil, err
	}
	return o.withURLs(enabled), nil
}

// enable turns a collector on and the wallet's others off. It needs a
// transaction.
func (o *Operations) enable(ctx context.Context, collector *models.Collector) (*models.Collector, error) {
	err := o.DB.DisableCollectors(ctx, collector.WalletID)
	if err != nil {
		return nil, err
	}
	return o.DB.EnableCollector(ctx, collector.ID)
}

func (o *Operations) managed(ctx context.Context, collectorID uuid.UUID) (*models.Collector, error) {
	collector, err := o.DB.GetCollectorByID(ctx, collectorID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Wallet(ctx, collector.WalletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, errs.ErrCollectorNotFound // someone else's answers like a missing one
	}
	return collector, nil
}

func (o *Operations) withURLs(c *models.Collector) *models.Collector {
	c.RedirectURL, c.WebhookURL = o.RedirectURLs[c.Provider], o.APIURL+"/webhooks/collectors/"+c.ID.String()
	if c.SandboxSecrets != nil {
		c.SandboxWebhookURL = c.WebhookURL + "/sandbox"
	}
	return c
}
