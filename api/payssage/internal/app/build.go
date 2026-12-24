package app

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"payssage/internal/authz"
	"payssage/internal/config"
	"payssage/internal/events"
	"payssage/internal/fakes/mercadopago"
	"payssage/internal/features/collectors"
	"payssage/internal/features/intents"
	"payssage/internal/features/oauth"
	"payssage/internal/features/orgs"
	"payssage/internal/features/sandbox"
	"payssage/internal/features/sellers"
	"payssage/internal/features/wallet_keys"
	"payssage/internal/features/wallets"
	"payssage/internal/features/webhook_deliveries"
	"payssage/internal/features/webhook_endpoints"
	"payssage/internal/features/webhook_events"
	"payssage/internal/features/webhooks"
	"payssage/internal/jobs"
	"payssage/internal/netguard"
	"payssage/internal/openapi"
	"payssage/internal/providers"
	"payssage/internal/providers/mercado_pago_provider"
	"payssage/internal/seal"
	"payssage/internal/sqlc"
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
	walletsRepo := wallets.NewRepo(q)
	oauthRepo := oauth.NewRepo(q)
	collectorsRepo := collectors.NewRepo(q)
	sellersRepo := sellers.NewRepo(q)
	intentsRepo := intents.NewRepo(q)
	endpointsRepo := webhook_endpoints.NewRepo(q)
	deliveriesRepo := webhook_deliveries.NewRepo(q)
	eventsRepo := webhook_events.NewRepo(q)
	az := authz.New(orgsRepo, walletsRepo)

	registry := providers.PaymentProviders{
		OAuth:    map[providers.Side]ports.OAuthProvider{},
		Payments: map[providers.Side]ports.PaymentAbstractionLayer{},
		Webhooks: map[providers.Side]ports.WebhookProvider{},
	}
	for onSandbox, mpConfig := range map[bool]config.MercadoPagoConfig{false: cfg.MercadoPagoConfig, true: sandboxMP} {
		side := providers.Side{Name: providers.MercadoPagoProvider, Sandbox: onSandbox}
		mp := mercado_pago_provider.NewProvider(mpConfig, intentsRepo, sellersRepo, httpClient, vault, onSandbox)
		registry.OAuth[side], registry.Payments[side], registry.Webhooks[side] = mp, mp, mp
	}

	emitter := &events.Emitter{Events: eventsRepo, Endpoints: endpointsRepo, Deliveries: deliveriesRepo, Jobs: d.Jobs, Tx: d.Tx}
	payments := intents.New(intents.Deps{
		Intents: intentsRepo, Refunds: intents.NewRefundRepo(q), Wallets: walletsRepo, Orgs: orgsRepo, Collectors: collectorsRepo,
		Sellers: sellersRepo, Authz: az, Registry: registry, TestMode: cfg.TestMode, UniventsWalletID: cfg.UniventsWalletID,
		Tx: d.Tx, Events: emitter, Jobs: d.Jobs, Vault: vault,
	})

	d.Jobs.Serve(jobs.Registry(jobs.Deps{
		Deliveries: deliveriesRepo,
		Events:     eventsRepo,
		Endpoints:  endpointsRepo,
		Intents:    intentsRepo,
		Payments:   payments,
		Sandbox:    sandboxStore,
		Sellers:    sellersRepo,
		Vault:      vault,
		HTTPClient: trusted.NewClient(httpTimeout),
		Enqueuer:   d.Jobs,
	}), jobs.Periodic()...)

	keys := wallet_keys.New(wallet_keys.Deps{Keys: wallet_keys.NewRepo(q), Authz: az, Secret: []byte(cfg.EncryptionKey)})
	srv := newServer(
		collectors.NewHandlers(collectors.New(collectors.Deps{
			Collectors: collectorsRepo, Orgs: orgsRepo, Authz: az,
		})),
		intents.NewHandlers(payments),
		oauth.NewHandlers(oauth.New(oauth.Deps{
			Wallets: walletsRepo, Orgs: orgsRepo, OAuth: oauthRepo, Collectors: collectorsRepo,
			Sellers: sellersRepo, Authz: az, Registry: registry, Vault: vault, Tx: d.Tx,
		})),
		orgs.NewHandlers(orgs.New(orgs.Deps{
			Orgs: orgsRepo, IDX: d.IDX.Client, Authz: az, Tx: d.Tx,
		})),
		sellers.NewHandlers(sellers.New(sellers.Deps{
			Sellers: sellersRepo, Wallets: walletsRepo, Orgs: orgsRepo, Authz: az,
		})),
		wallet_keys.NewHandlers(keys),
		wallets.NewHandlers(wallets.New(wallets.Deps{
			Wallets: walletsRepo, Orgs: orgsRepo, Collectors: collectorsRepo, Authz: az,
			Intents: intentsRepo, Sellers: sellersRepo,
		})),
		webhook_deliveries.NewHandlers(webhook_deliveries.New(webhook_deliveries.Deps{
			Deliveries: deliveriesRepo, Endpoints: endpointsRepo, Wallets: walletsRepo, Orgs: orgsRepo, Authz: az,
		})),
		webhook_endpoints.NewHandlers(webhook_endpoints.New(webhook_endpoints.Deps{
			Endpoints: endpointsRepo, Wallets: walletsRepo, Orgs: orgsRepo, Authz: az,
			Trusted: trusted,
		})),
		webhook_events.NewHandlers(webhook_events.New(webhook_events.Deps{
			Events: eventsRepo, Wallets: walletsRepo, Orgs: orgsRepo, Authz: az,
		})),
		webhooks.NewHandlers(webhooks.New(webhooks.Deps{Payments: payments, Registry: registry})),
	)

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
