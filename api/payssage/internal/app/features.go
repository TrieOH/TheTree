package app

import (
	"fmt"

	"lib/crypto"
	"payssage/gen/db"
	queued "payssage/gen/jobs"
	"payssage/gen/server"
	"payssage/internal/features/accounts"
	"payssage/internal/features/audit_log"
	"payssage/internal/features/collectors"
	"payssage/internal/features/deletion"
	"payssage/internal/features/groups"
	"payssage/internal/features/intents"
	"payssage/internal/features/notifications"
	"payssage/internal/features/oauth"
	"payssage/internal/features/orgs"
	"payssage/internal/features/reports"
	"payssage/internal/features/sandbox"
	"payssage/internal/features/sellers"
	"payssage/internal/features/transfers"
	"payssage/internal/features/wallet_keys"
	"payssage/internal/features/wallets"
	"payssage/internal/features/webhook_deliveries"
	"payssage/internal/features/webhook_endpoints"
	"payssage/internal/features/webhook_events"
	"payssage/internal/features/webhooks"
	"payssage/internal/providers"
	"payssage/internal/rules/authz"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/netguard"
	"resty.dev/v3"
)

// features are Payssage's features, each with what it needs.
type features struct {
	db    *db.DB
	audit *audit_log.Log

	accounts          *accounts.Operations
	auditLog          *audit_log.Operations
	collectors        *collectors.Operations
	deletion          *deletion.Operations
	groups            *groups.Operations
	intents           *intents.Operations
	notifications     *notifications.Operations
	oauth             *oauth.Operations
	orgs              *orgs.Operations
	reports           *reports.Operations
	sandbox           *sandbox.Operations
	sellers           *sellers.Operations
	transfers         *transfers.Operations
	walletKeys        *wallet_keys.Operations
	wallets           *wallets.Operations
	webhookDeliveries *webhook_deliveries.Operations
	webhookEndpoints  *webhook_endpoints.Operations
	webhookEvents     *webhook_events.Operations
	webhooks          *webhooks.Operations
}

// newFeatures builds every feature. The ones that others need come first.
func newFeatures(cfg Config, d *backend.Deps) (*features, error) {
	queries, queue := db.NewDB(d.DB), queued.NewQueue(d.Jobs)
	vault, err := crypto.NewVault(cfg.EncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("ENCRYPTION_KEY: %w", err)
	}
	trusted, err := netguard.ParseTrusted(cfg.WebhookTrustedHosts)
	if err != nil {
		return nil, fmt.Errorf("WEBHOOK_TRUSTED_HOSTS: %w", err)
	}
	az, auditLog := authz.New(queries), audit_log.NewLog(queries, d.Jobs)
	apps := newProviders(cfg, queries, vault)
	emitter := &webhook_events.Emitter{DB: queries, Queue: queue}

	f := &features{db: queries, audit: auditLog}
	f.accounts = accounts.New(accounts.Deps{DB: queries, IDX: d.IDX.Client, Audit: auditLog})
	f.intents = intents.New(intents.Deps{
		DB: queries, Apps: apps, Authz: az, Audit: auditLog, TestMode: cfg.TestMode, Events: emitter, Queue: queue, Vault: vault,
	})
	f.oauth = oauth.New(oauth.Deps{
		DB: queries, Authz: az, Audit: auditLog, Apps: apps, Vault: vault, Events: emitter, Payments: f.intents,
	})

	f.auditLog = audit_log.New(audit_log.Deps{DB: queries, Authz: az})
	f.collectors = collectors.New(collectors.Deps{
		DB: queries, Authz: az, Apps: apps, Vault: vault, Audit: auditLog,
		APIURL: cfg.APIURL, RedirectURLs: map[string]string{providers.MercadoPago: cfg.MpRedirectURI},
	})
	f.deletion = deletion.New(deletion.Deps{DB: queries, Authz: az, Audit: auditLog, Queue: queue})
	f.groups = groups.New(groups.Deps{DB: queries, Authz: az})
	f.notifications = notifications.New(notifications.Deps{DB: queries, IDX: d.IDX.Client, Email: d.Email, Queue: queue, AppURL: cfg.AppURL})
	f.orgs = orgs.New(orgs.Deps{DB: queries, IDX: d.IDX.Client, Authz: az, Audit: auditLog, Queue: queue})
	f.reports = reports.New(reports.Deps{DB: queries, Authz: az})
	f.sandbox = sandbox.New(sandbox.Deps{DB: queries})
	f.sellers = sellers.New(sellers.Deps{DB: queries, Apps: apps, Vault: vault, Authz: az, Audit: auditLog})
	f.transfers = transfers.New(transfers.Deps{DB: queries, Authz: az, Queue: queue, Audit: auditLog})
	f.walletKeys = wallet_keys.New(wallet_keys.Deps{DB: queries, Authz: az, Audit: auditLog, Secret: []byte(cfg.EncryptionKey)})
	f.wallets = wallets.New(wallets.Deps{DB: queries, Apps: apps, Authz: az, Audit: auditLog, Accounts: f.accounts})
	f.webhookDeliveries = webhook_deliveries.New(webhook_deliveries.Deps{
		DB: queries, Authz: az, Events: emitter, Audit: auditLog, Queue: queue, HTTPClient: resty.NewWithClient(trusted.NewClient(httpTimeout)),
	})
	f.webhookEndpoints = webhook_endpoints.New(webhook_endpoints.Deps{DB: queries, Authz: az, Trusted: trusted, Events: emitter, Audit: auditLog})
	f.webhookEvents = webhook_events.New(webhook_events.Deps{DB: queries, Authz: az})
	f.webhooks = webhooks.New(webhooks.Deps{Payments: f.intents, Sellers: f.oauth, Apps: apps})
	return f, nil
}

func (f *features) server() *server.Server {
	return server.New(
		f.accounts,
		f.auditLog,
		f.collectors,
		f.deletion,
		f.groups,
		f.intents,
		f.notifications,
		f.oauth,
		f.orgs,
		f.reports,
		f.sandbox,
		f.sellers,
		f.transfers,
		f.walletKeys,
		f.wallets,
		f.webhookDeliveries,
		f.webhookEndpoints,
		f.webhookEvents,
		f.webhooks,
	)
}
