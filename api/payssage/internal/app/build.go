package app

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"lib/crypto"
	"payssage/gen/db"
	queued "payssage/gen/jobs"
	"payssage/gen/openapi"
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
	"payssage/internal/jobs"
	"payssage/internal/providers"
	"payssage/internal/providers/fakes/mercadopago"
	fakestripe "payssage/internal/providers/fakes/stripe"
	"payssage/internal/providers/mercado_pago"
	"payssage/internal/providers/stripe"
	"payssage/internal/rules/authz"
	"payssage/models"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/netguard"
	"github.com/go-chi/chi/v5"
	"resty.dev/v3"
)

// httpTimeout bounds Payssage's outgoing calls: provider APIs and tenant
// webhook deliveries.
const httpTimeout = 15 * time.Second

// Build wires Payssage onto the kit (ADR-0014, ADR-0015).
func Build(cfg Config) backend.BuildFunc {
	return func(_ context.Context, d *backend.Deps, r chi.Router) error {
		return mount(cfg, d, r, d.Chains)
	}
}

type chains = map[string][]func(http.Handler) http.Handler

// mount serves every route on r. Tests pass their own resolve, so they serve
// the same routes.
func mount(cfg Config, d *backend.Deps, r chi.Router, resolve func(httpserver.Primitives) (chains, error)) error {
	err := cfg.ResolveProviders()
	if err != nil {
		return err
	}
	queries := db.NewDB(d.DB)
	if cfg.TestMode {
		r.Mount(FakeMercadoPagoPath, http.StripPrefix(FakeMercadoPagoPath,
			mercadopago.New(fakeApp(cfg, cfg.MercadoPagoConfig, "/webhooks/mercadopago"))))
		r.Mount(FakeStripePath, http.StripPrefix(FakeStripePath, fakestripe.New(cfg.APIURL+FakeStripePath)))
	}
	sandboxOps := sandbox.New(sandbox.Deps{DB: queries})
	sandboxMP := cfg.SandboxMercadoPago()
	r.Mount(SandboxMercadoPagoPath, http.StripPrefix(SandboxMercadoPagoPath,
		mercadopago.NewOnline(fakeApp(cfg, sandboxMP, "/webhooks/mercadopago/sandbox"), sandboxOps)))
	vault, err := crypto.NewVault(cfg.EncryptionKey)
	if err != nil {
		return err
	}
	httpClient := resty.New().SetTimeout(httpTimeout)
	trusted, err := netguard.ParseTrusted(cfg.WebhookTrustedHosts)
	if err != nil {
		return fmt.Errorf("WEBHOOK_TRUSTED_HOSTS: %w", err)
	}

	az := authz.New(queries)
	auditLog := audit_log.NewLog(queries, d.Jobs)

	mpLive := mercado_pago.Settings{APIURL: cfg.MpAPIURL, AuthURL: cfg.MpAuthURL, RedirectURL: cfg.MpRedirectURI}
	mpFake := mercado_pago.Settings{APIURL: sandboxMP.MpAPIURL, AuthURL: sandboxMP.MpAuthURL, RedirectURL: cfg.MpRedirectURI}
	stripeSettings := stripe.Settings{
		APIURL: cfg.StripeAPIURL, ConnectURL: cfg.StripeConnectURL, ReturnURL: cfg.APIURL + "/providers/stripe/return", AnyKey: cfg.TestMode,
	}
	providerApps := &providers.Apps{
		DB: queries, Vault: vault,
		Platform: mercadoPagoApp(cfg.MercadoPagoConfig, false),
		Sandbox:  mercadoPagoApp(sandboxMP, true),
		Providers: map[string]func(models.ProviderApp) providers.Provider{
			providers.MercadoPago: func(app models.ProviderApp) providers.Provider {
				settings := mpLive
				if app.Sandbox {
					settings = mpFake
				}
				return mercado_pago.NewProvider(settings, app, queries, httpClient, vault)
			},
			providers.Stripe: func(app models.ProviderApp) providers.Provider {
				return stripe.NewProvider(stripeSettings, app, queries, httpClient)
			},
		},
	}

	queue := queued.NewQueue(d.Jobs)
	emitter := &webhook_events.Emitter{DB: queries, Queue: queue}
	payments := intents.New(intents.Deps{
		DB: queries, Apps: providerApps, Authz: az, Audit: auditLog, TestMode: cfg.TestMode, Events: emitter, Queue: queue, Vault: vault,
	})
	connections := oauth.New(oauth.Deps{
		DB: queries, Authz: az, Audit: auditLog, Apps: providerApps, Vault: vault, Events: emitter, Payments: payments,
	})
	closing := accounts.New(accounts.Deps{
		DB: queries, IDX: d.IDX.Client, Audit: auditLog,
	})
	deletions := deletion.New(deletion.Deps{DB: queries, Authz: az, Audit: auditLog, Queue: queue})
	sellerOps := sellers.New(sellers.Deps{DB: queries, Apps: providerApps, Vault: vault, Authz: az, Audit: auditLog})
	keys := wallet_keys.New(wallet_keys.Deps{DB: queries, Authz: az, Audit: auditLog, Secret: []byte(cfg.EncryptionKey)})
	srv := server.New(
		closing,
		audit_log.New(audit_log.Deps{DB: queries, Authz: az}),
		collectors.New(collectors.Deps{
			DB: queries, Authz: az, Apps: providerApps, Vault: vault, Audit: auditLog,
			APIURL: cfg.APIURL, RedirectURLs: map[string]string{providers.MercadoPago: cfg.MpRedirectURI},
		}),
		deletions,
		groups.New(groups.Deps{DB: queries, Authz: az}),
		payments,
		notifications.New(notifications.Deps{DB: queries, IDX: d.IDX.Client, Email: d.Email, Queue: queue, AppURL: cfg.AppURL}),
		connections,
		orgs.New(orgs.Deps{DB: queries, IDX: d.IDX.Client, Authz: az, Audit: auditLog, Queue: queue}),
		reports.New(reports.Deps{DB: queries, Authz: az}),
		sandboxOps,
		sellerOps,
		transfers.New(transfers.Deps{DB: queries, Authz: az, Queue: queue, Audit: auditLog}),
		keys,
		wallets.New(wallets.Deps{DB: queries, Apps: providerApps, Authz: az, Audit: auditLog, Accounts: closing}),
		webhook_deliveries.New(webhook_deliveries.Deps{
			DB: queries, Authz: az, Events: emitter, Audit: auditLog, Queue: queue, HTTPClient: resty.NewWithClient(trusted.NewClient(httpTimeout)),
		}),
		webhook_endpoints.New(webhook_endpoints.Deps{
			DB: queries, Authz: az, Trusted: trusted, Events: emitter, Audit: auditLog,
		}),
		webhook_events.New(webhook_events.Deps{DB: queries, Authz: az}),
		webhooks.New(webhooks.Deps{Payments: payments, Sellers: connections, Apps: providerApps}),
	)

	err = d.Jobs.Start(srv, jobs.NewEraser(jobs.Deps{DB: queries, Audit: auditLog, Sellers: connections}), auditLog)
	if err != nil {
		return err
	}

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
func fakeApp(cfg Config, c MercadoPagoConfig, webhooks string) mercadopago.App {
	return mercadopago.App{
		ClientID: c.MpClientID, ClientSecret: c.MpClientSecret, RedirectURI: c.MpRedirectURI, PublicURL: c.MpAuthURL,
		WebhookURL: cfg.LocalURL() + webhooks, WebhookSecret: c.MpWebhookSecret,
	}
}

func mercadoPagoApp(c MercadoPagoConfig, sandbox bool) models.ProviderApp {
	return models.ProviderApp{
		Sandbox: sandbox, Provider: providers.MercadoPago, ClientID: c.MpClientID,
		ClientSecret: c.MpClientSecret, WebhookSecret: c.MpWebhookSecret,
	}
}
