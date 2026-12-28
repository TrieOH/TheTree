package app

import (
	"context"
	"fmt"
	"net/http"
	"payssage/gen/server"
	"time"

	"payssage/gen/db"
	"payssage/gen/openapi"
	"payssage/internal/apps"
	"payssage/internal/audit"
	"payssage/internal/authz"
	"payssage/internal/config"
	"payssage/internal/events"
	"payssage/internal/fakes/mercadopago"
	fakestripe "payssage/internal/fakes/stripe"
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
	webhookjobs "payssage/internal/features/webhooks/jobs"
	"payssage/internal/jobs"
	"payssage/internal/netguard"
	"payssage/internal/notify"
	"payssage/internal/providers/mercado_pago_provider"
	"payssage/internal/providers/stripe"
	"payssage/internal/seal"
	"payssage/models"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/httpserver"

	"github.com/go-chi/chi/v5"
	"resty.dev/v3"
)

// httpTimeout bounds Payssage's outgoing calls: provider APIs and tenant
// webhook deliveries.
const httpTimeout = 15 * time.Second

// Build wires Payssage onto the kit (ADR-0014, ADR-0015).
func Build(cfg config.Config) backend.BuildFunc {
	return func(_ context.Context, d *backend.Deps, r chi.Router) error {
		return mount(cfg, d, r, d.Chains)
	}
}

type chains = map[string][]func(http.Handler) http.Handler

// mount serves every route on r. Tests pass their own resolve, so they serve
// the same routes.
func mount(cfg config.Config, d *backend.Deps, r chi.Router, resolve func(httpserver.Primitives) (chains, error)) error {
	err := cfg.ResolveProviders()
	if err != nil {
		return err
	}
	queries := db.NewDB(d.DB)
	if cfg.TestMode {
		r.Mount(config.FakeMercadoPagoPath, http.StripPrefix(config.FakeMercadoPagoPath,
			mercadopago.New(fakeApp(cfg, cfg.MercadoPagoConfig, "/webhooks/mercadopago"))))
		r.Mount(config.FakeStripePath, http.StripPrefix(config.FakeStripePath, fakestripe.New(cfg.APIURL+config.FakeStripePath)))
	}
	sandboxStore := &sandbox.Store{DB: queries}
	sandboxMP := cfg.SandboxMercadoPago()
	r.Mount(config.SandboxMercadoPagoPath, http.StripPrefix(config.SandboxMercadoPagoPath,
		mercadopago.NewOnline(fakeApp(cfg, sandboxMP, "/webhooks/mercadopago/sandbox"), sandboxStore)))
	vault, err := seal.NewVault(cfg.EncryptionKey)
	if err != nil {
		return err
	}
	httpClient := resty.New().SetTimeout(httpTimeout)
	trusted, err := netguard.ParseTrusted(cfg.WebhookTrustedHosts)
	if err != nil {
		return fmt.Errorf("WEBHOOK_TRUSTED_HOSTS: %w", err)
	}

	az := authz.New(queries)
	auditLog := audit.New(queries, d.Jobs)

	mpLive := mercado_pago_provider.Settings{APIURL: cfg.MpAPIURL, AuthURL: cfg.MpAuthURL, RedirectURL: cfg.MpRedirectURI}
	mpFake := mercado_pago_provider.Settings{APIURL: sandboxMP.MpAPIURL, AuthURL: sandboxMP.MpAuthURL, RedirectURL: cfg.MpRedirectURI}
	stripeSettings := stripe.Settings{
		APIURL: cfg.StripeAPIURL, ConnectURL: cfg.StripeConnectURL, ReturnURL: cfg.APIURL + "/providers/stripe/return", AnyKey: cfg.TestMode,
	}
	providerApps := &apps.Apps{
		DB: queries, Vault: vault,
		Platform: mercadoPagoApp(cfg.MercadoPagoConfig, false),
		Sandbox:  mercadoPagoApp(sandboxMP, true),
		Providers: map[string]func(models.ProviderApp) apps.Provider{
			apps.MercadoPago: func(app models.ProviderApp) apps.Provider {
				settings := mpLive
				if app.Sandbox {
					settings = mpFake
				}
				return mercado_pago_provider.NewProvider(settings, app, queries, httpClient, vault)
			},
			apps.Stripe: func(app models.ProviderApp) apps.Provider {
				return stripe.NewProvider(stripeSettings, app, queries, httpClient)
			},
		},
	}

	emitter := &events.Emitter{DB: queries, Jobs: d.Jobs}
	payments := intents.New(intents.Deps{
		DB: queries, Apps: providerApps, Authz: az, Audit: auditLog, TestMode: cfg.TestMode, Events: emitter, Jobs: d.Jobs, Vault: vault,
	})
	connections := oauth.New(oauth.Deps{
		DB: queries, Authz: az, Audit: auditLog, Apps: providerApps, Vault: vault, Events: emitter, Payments: payments,
	})
	closing := accounts.New(accounts.Deps{
		DB: queries, IDX: d.IDX.Client, Audit: auditLog,
	})
	deletions := deletion.New(deletion.Deps{DB: queries, Authz: az, Audit: auditLog, Jobs: d.Jobs, Sellers: connections})
	sellerOps := sellers.New(sellers.Deps{DB: queries, Apps: providerApps, Vault: vault, Authz: az, Audit: auditLog})
	d.Jobs.Serve(jobs.Registry(jobs.Deps{
		DB:       queries,
		Webhooks: webhookjobs.Deps{DB: queries, HTTPClient: trusted.NewClient(httpTimeout), Jobs: d.Jobs},
		Payments: payments,
		Sandbox:  sandboxStore,
		Notifier: notify.New(notify.Deps{DB: queries, IDX: d.IDX.Client, Email: d.Email, Jobs: d.Jobs, AppURL: cfg.AppURL}),
		Audit:    auditLog,
		Deletion: deletions,
		Accounts: closing,
		Sellers:  sellerOps,
	}), jobs.Periodic()...)

	keys := wallet_keys.New(wallet_keys.Deps{DB: queries, Authz: az, Audit: auditLog, Secret: []byte(cfg.EncryptionKey)})
	srv := server.New(
		closing,
		audit_log.New(audit_log.Deps{DB: queries, Authz: az}),
		collectors.New(collectors.Deps{
			DB: queries, Authz: az, Apps: providerApps, Vault: vault, Audit: auditLog,
			APIURL: cfg.APIURL, RedirectURLs: map[string]string{apps.MercadoPago: cfg.MpRedirectURI},
		}),
		deletions,
		groups.New(groups.Deps{DB: queries, Authz: az}),
		payments,
		notifications.New(notifications.Deps{DB: queries}),
		connections,
		orgs.New(orgs.Deps{DB: queries, IDX: d.IDX.Client, Authz: az, Audit: auditLog, Jobs: d.Jobs}),
		reports.New(reports.Deps{DB: queries, Authz: az}),
		sellerOps,
		transfers.New(transfers.Deps{DB: queries, Authz: az, Jobs: d.Jobs, Audit: auditLog}),
		keys,
		wallets.New(wallets.Deps{DB: queries, Apps: providerApps, Authz: az, Audit: auditLog, Accounts: closing}),
		webhook_deliveries.New(webhook_deliveries.Deps{DB: queries, Authz: az, Events: emitter, Audit: auditLog}),
		webhook_endpoints.New(webhook_endpoints.Deps{
			DB: queries, Authz: az, Trusted: trusted, Events: emitter, Audit: auditLog,
		}),
		webhook_events.New(webhook_events.Deps{DB: queries, Authz: az}),
		webhooks.New(webhooks.Deps{Payments: payments, Sellers: connections, Apps: providerApps}),
	)

	r.Get("/providers/{provider}/return", connections.Return)
	auth, err := resolve(primitives(d.IDX.Auth, keys))
	if err != nil {
		return err
	}
	err = guardLegal(auth, cfg.LegalAcceptanceRequired)
	if err != nil {
		return err
	}
	// Capture raw body before strict-server decoding so webhook handlers see
	// the exact bytes for signature verification.
	openapi.Mount(r, srv, auth, httpserver.CaptureRawBody("/webhooks/"))
	return nil
}

// fakeApp is the app a fake MercadoPago serves, for the provider that uses c.
func fakeApp(cfg config.Config, c config.MercadoPagoConfig, webhooks string) mercadopago.App {
	return mercadopago.App{
		ClientID: c.MpClientID, ClientSecret: c.MpClientSecret, RedirectURI: c.MpRedirectURI, PublicURL: c.MpAuthURL,
		WebhookURL: cfg.LocalURL() + webhooks, WebhookSecret: c.MpWebhookSecret,
	}
}

func mercadoPagoApp(c config.MercadoPagoConfig, sandbox bool) models.ProviderApp {
	return models.ProviderApp{
		Sandbox: sandbox, Provider: apps.MercadoPago, ClientID: c.MpClientID,
		ClientSecret: c.MpClientSecret, WebhookSecret: c.MpWebhookSecret,
	}
}
