package app

import (
	"context"
	"fmt"
	"net/http"
	"time"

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
	"payssage/internal/jobs"
	"payssage/internal/netguard"
	"payssage/internal/notify"
	"payssage/internal/openapi"
	"payssage/internal/providers/mercado_pago_provider"
	"payssage/internal/providers/stripe"
	"payssage/internal/seal"
	"payssage/internal/sqlc"
	"payssage/models"
	"payssage/ports"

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
	if cfg.TestMode {
		r.Mount(config.FakeMercadoPagoPath, http.StripPrefix(config.FakeMercadoPagoPath,
			mercadopago.New(fakeApp(cfg, cfg.MercadoPagoConfig, "/webhooks/mercadopago"))))
		r.Mount(config.FakeStripePath, http.StripPrefix(config.FakeStripePath, fakestripe.New(cfg.APIURL+config.FakeStripePath)))
	}
	sandboxStore := &sandbox.Store{Queries: sqlc.New(d.DB), Tx: d.Tx}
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

	q := sqlc.New(d.DB)
	orgsRepo := orgs.NewRepo(q)
	invitationsRepo := orgs.NewInvitationRepo(q)
	walletsRepo := wallets.NewRepo(q)
	oauthRepo := oauth.NewRepo(q)
	collectorsRepo := collectors.NewRepo(q)
	sellersRepo := sellers.NewRepo(q)
	intentsRepo := intents.NewRepo(q)
	groupsRepo := groups.NewRepo(q)
	endpointsRepo := webhook_endpoints.NewRepo(q)
	deliveriesRepo := webhook_deliveries.NewRepo(q)
	eventsRepo := webhook_events.NewRepo(q)
	az := authz.New(orgsRepo, walletsRepo)
	auditRepo := audit_log.NewRepo(q)
	auditLog := &audit.Log{Entries: auditRepo, Jobs: d.Jobs}

	mpLive := mercado_pago_provider.Settings{APIURL: cfg.MpAPIURL, AuthURL: cfg.MpAuthURL, RedirectURL: cfg.MpRedirectURI}
	mpFake := mercado_pago_provider.Settings{APIURL: sandboxMP.MpAPIURL, AuthURL: sandboxMP.MpAuthURL, RedirectURL: cfg.MpRedirectURI}
	stripeSettings := stripe.Settings{
		APIURL: cfg.StripeAPIURL, ConnectURL: cfg.StripeConnectURL, ReturnURL: cfg.APIURL + "/providers/stripe/return", AnyKey: cfg.TestMode,
	}
	providerApps := &apps.Apps{
		Collectors: collectorsRepo, Vault: vault, Tx: d.Tx, OurOwner: cfg.UniventsWalletID,
		Ours:    mercadoPagoApp(cfg.MercadoPagoConfig, false),
		Sandbox: mercadoPagoApp(sandboxMP, true),
		Providers: map[string]func(models.ProviderApp) ports.Provider{
			apps.MercadoPago: func(app models.ProviderApp) ports.Provider {
				settings := mpLive
				if app.Sandbox {
					settings = mpFake
				}
				return mercado_pago_provider.NewProvider(settings, app, intentsRepo, sellersRepo, httpClient, vault)
			},
			apps.Stripe: func(app models.ProviderApp) ports.Provider {
				return stripe.NewProvider(stripeSettings, app, intentsRepo, sellersRepo, httpClient)
			},
		},
	}

	emitter := &events.Emitter{Events: eventsRepo, Endpoints: endpointsRepo, Deliveries: deliveriesRepo, Jobs: d.Jobs, Tx: d.Tx}
	payments := intents.New(intents.Deps{
		Intents: intentsRepo, Refunds: intents.NewRefundRepo(q), Groups: groupsRepo, Wallets: walletsRepo, Apps: providerApps,
		Sellers: sellersRepo, Authz: az, Tx: d.Tx, Audit: auditLog, TestMode: cfg.TestMode, UniventsWalletID: cfg.UniventsWalletID,
		Events: emitter, Jobs: d.Jobs, Vault: vault,
	})

	connections := oauth.New(oauth.Deps{
		Wallets: walletsRepo, OAuth: oauthRepo, Sellers: sellersRepo, Authz: az, Tx: d.Tx, Audit: auditLog, Apps: providerApps, Vault: vault,
		Events: emitter, Payments: payments, UniventsWalletID: cfg.UniventsWalletID,
	})

	notificationsRepo := notifications.NewRepo(q)
	closing := accounts.New(accounts.Deps{
		Accounts: accounts.NewRepo(q), IdentityX: &accounts.IdentityX{Config: cfg.IdentityX, HTTP: httpClient}, Orgs: orgsRepo, Authz: az,
		Tx: d.Tx, Audit: auditLog, UniventsWalletID: cfg.UniventsWalletID,
	})
	deletions := deletion.New(deletion.Deps{
		Deletion: deletion.NewRepo(q), Wallets: walletsRepo, Orgs: orgsRepo, Authz: az, Tx: d.Tx, Audit: auditLog, Jobs: d.Jobs,
	})
	d.Jobs.Serve(jobs.Registry(jobs.Deps{
		Notifier: notify.New(notify.Deps{
			Notifications: notificationsRepo, Wallets: walletsRepo, Invitations: invitationsRepo, IDX: d.IDX.Client, Email: d.Email, Jobs: d.Jobs, AppURL: cfg.AppURL,
		}),
		Deliveries: deliveriesRepo,
		Events:     eventsRepo,
		Endpoints:  endpointsRepo,
		Intents:    intentsRepo,
		Payments:   payments,
		Sandbox:    sandboxStore,
		OAuth:      oauthRepo,
		Sellers:    sellersRepo,
		Vault:      vault,
		Audit:      auditLog,
		Deletion:   deletions,
		Accounts:   closing,
		HTTPClient: trusted.NewClient(httpTimeout),
		Enqueuer:   d.Jobs,
	}), jobs.Periodic()...)

	keys := wallet_keys.New(wallet_keys.Deps{Keys: wallet_keys.NewRepo(q), Authz: az, Tx: d.Tx, Audit: auditLog, Secret: []byte(cfg.EncryptionKey)})
	srv := newServer(
		accounts.NewHandlers(closing),
		audit_log.NewHandlers(audit_log.New(audit_log.Deps{Entries: auditRepo, Authz: az})),
		collectors.NewHandlers(collectors.New(collectors.Deps{
			Collectors: collectorsRepo, Intents: intentsRepo, Sellers: sellersRepo, Authz: az, Apps: providerApps,
			Vault: vault, Tx: d.Tx, Audit: auditLog, APIURL: cfg.APIURL, RedirectURLs: map[string]string{apps.MercadoPago: cfg.MpRedirectURI},
		})),
		deletion.NewHandlers(deletions),
		groups.NewHandlers(groups.New(groups.Deps{Groups: groupsRepo, Wallets: walletsRepo, Authz: az})),
		intents.NewHandlers(payments),
		notifications.NewHandlers(notifications.New(notifications.Deps{Notifications: notificationsRepo, Authz: az})),
		oauth.NewHandlers(connections),
		orgs.NewHandlers(orgs.New(orgs.Deps{
			Orgs: orgsRepo, Invitations: invitationsRepo, IDX: d.IDX.Client, Authz: az, Tx: d.Tx, Audit: auditLog, Jobs: d.Jobs,
		})),
		reports.NewHandlers(reports.New(reports.Deps{Reports: reports.NewRepo(q), Authz: az})),
		sellers.NewHandlers(sellers.New(sellers.Deps{
			Sellers: sellersRepo, Wallets: walletsRepo, Apps: providerApps, Authz: az, Tx: d.Tx, Audit: auditLog,
		})),
		transfers.NewHandlers(transfers.New(transfers.Deps{
			Transfers: transfers.NewRepo(q), Orgs: orgsRepo, Wallets: walletsRepo, Authz: az, Jobs: d.Jobs, Tx: d.Tx, Audit: auditLog,
		})),
		wallet_keys.NewHandlers(keys),
		wallets.NewHandlers(wallets.New(wallets.Deps{
			Wallets: walletsRepo, Orgs: orgsRepo, Apps: providerApps, Authz: az, Tx: d.Tx, Audit: auditLog,
			Intents: intentsRepo, Sellers: sellersRepo, Accounts: closing,
		})),
		webhook_deliveries.NewHandlers(webhook_deliveries.New(webhook_deliveries.Deps{
			Deliveries: deliveriesRepo, Endpoints: endpointsRepo, Wallets: walletsRepo, Orgs: orgsRepo, Authz: az, Events: emitter, Audit: auditLog,
		})),
		webhook_endpoints.NewHandlers(webhook_endpoints.New(webhook_endpoints.Deps{
			Endpoints: endpointsRepo, Wallets: walletsRepo, Orgs: orgsRepo, Authz: az,
			Trusted: trusted, Deliveries: deliveriesRepo, Events: emitter, Tx: d.Tx, Audit: auditLog,
		})),
		webhook_events.NewHandlers(webhook_events.New(webhook_events.Deps{
			Events: eventsRepo, Wallets: walletsRepo, Orgs: orgsRepo, Authz: az,
		})),
		webhooks.NewHandlers(webhooks.New(webhooks.Deps{Payments: payments, Sellers: connections, Apps: providerApps})),
	)

	r.Get("/providers/{provider}/return", connections.Return)
	auth, err := resolve(primitives(d.IDX.Auth, keys, cfg.UniventsKeySHA256))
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
