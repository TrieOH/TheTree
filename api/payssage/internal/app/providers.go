package app

import (
	"net/http"

	"lib/crypto"
	"payssage/gen/db"
	"payssage/internal/features/sandbox"
	"payssage/internal/providers"
	"payssage/internal/providers/fakes/mercadopago"
	fakestripe "payssage/internal/providers/fakes/stripe"
	"payssage/internal/providers/mercado_pago"
	"payssage/internal/providers/stripe"
	"payssage/models"

	"github.com/go-chi/chi/v5"
	"resty.dev/v3"
)

// newProviders are the payment providers, ready for any app: MercadoPago, its
// fake for the sandbox, and Stripe.
func newProviders(cfg Config, queries *db.DB, vault *crypto.Vault) *providers.Apps {
	sandboxed, client := cfg.SandboxMercadoPago(), resty.New().SetTimeout(httpTimeout)
	mpLive := mercado_pago.Settings{APIURL: cfg.MpAPIURL, AuthURL: cfg.MpAuthURL, RedirectURL: cfg.MpRedirectURI}
	mpFake := mercado_pago.Settings{APIURL: sandboxed.MpAPIURL, AuthURL: sandboxed.MpAuthURL, RedirectURL: cfg.MpRedirectURI}
	stripeSettings := stripe.Settings{
		APIURL: cfg.StripeAPIURL, ConnectURL: cfg.StripeConnectURL, ReturnURL: cfg.APIURL + "/providers/stripe/return", AnyKey: cfg.TestMode,
	}
	return &providers.Apps{
		DB: queries, Vault: vault,
		Platform: mercadoPagoApp(cfg.MercadoPagoConfig, false),
		Sandbox:  mercadoPagoApp(sandboxed, true),
		Providers: map[string]func(models.ProviderApp) providers.Provider{
			providers.MercadoPago: func(app models.ProviderApp) providers.Provider {
				settings := mpLive
				if app.Sandbox {
					settings = mpFake
				}
				return mercado_pago.NewProvider(settings, app, queries, client, vault)
			},
			providers.Stripe: func(app models.ProviderApp) providers.Provider {
				return stripe.NewProvider(stripeSettings, app, queries, client)
			},
		},
	}
}

// mountFakes serves the fake MercadoPago of the sandbox, which every deploy has.
// In test mode, fakes stand for the real providers too.
func mountFakes(cfg Config, r chi.Router, store *sandbox.Operations) {
	serve := func(path string, fake http.Handler) { r.Mount(path, http.StripPrefix(path, fake)) }
	serve(SandboxMercadoPagoPath, mercadopago.NewOnline(fakeApp(cfg, cfg.SandboxMercadoPago(), "/webhooks/mercadopago/sandbox"), store))
	if cfg.TestMode {
		serve(FakeMercadoPagoPath, mercadopago.New(fakeApp(cfg, cfg.MercadoPagoConfig, "/webhooks/mercadopago")))
		serve(FakeStripePath, fakestripe.New(cfg.APIURL+FakeStripePath))
	}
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
