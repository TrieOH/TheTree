package config

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"uuid"

	"github.com/TrieOH/ts/kit/backend/identityx"
	libconfig "github.com/TrieOH/ts/kit/config"
)

type Config struct {
	MercadoPagoConfig

	libconfig.Server
	libconfig.CORS

	IdentityX identityx.Config

	Postgres libconfig.Postgres `envPrefix:"PAYSSAGE_"`
	Jobs     libconfig.Jobs
	SMTP     libconfig.SMTP

	// AppURL is the website, where emails point to.
	AppURL string `env:"APP_URL,required"`

	// EncryptionKey seals provider tokens in the database: 32 bytes, in hex.
	EncryptionKey string `env:"ENCRYPTION_KEY,required"`

	// UniventsKeySHA256 names the one IdentityX API key still accepted, until
	// Univents moves to a wallet key. Required, so a deploy can't cut
	// Univents off by forgetting it.
	UniventsKeySHA256 string `env:"UNIVENTS_KEY_SHA256,required"`
	// UniventsWalletID is the wallet that still gets what only Univents needs.
	UniventsWalletID uuid.UUID `env:"UNIVENTS_WALLET_ID"`

	// StripeAPIURL and StripeConnectURL are Stripe's addresses. Empty means
	// the real ones, or in test mode the fake this server runs.
	StripeAPIURL     string `env:"STRIPE_API_URL"`
	StripeConnectURL string `env:"STRIPE_CONNECT_URL"`

	// TestMode is about the whole server, for local development, CI and
	// tests: every provider address is a fake, and the /testmode routes are
	// on. Never on in production.
	TestMode bool `env:"TEST_MODE"`

	// WebhookTrustedHosts lists internal destinations tenant webhooks may
	// reach (hostnames, IPs, CIDRs, comma-separated), e.g. a sibling service
	// on the same Docker network. Empty allows public hosts only.
	WebhookTrustedHosts string `env:"WEBHOOK_TRUSTED_HOSTS"`
}

type MercadoPagoConfig struct {
	MpRedirectURI string `env:"MP_REDIRECT_URI,required"`

	// Our own app, from before collectors. The first time it's needed it is
	// saved as the collector of our own wallet (UNIVENTS_WALLET_ID), and then
	// these three can be removed.
	MpClientID      string `env:"MP_CLIENT_ID"`
	MpClientSecret  string `env:"MP_CLIENT_SECRET"`
	MpWebhookSecret string `env:"MP_WEBHOOK_SECRET"`

	// MpAPIURL is MercadoPago's API, and MpAuthURL the site a seller approves
	// the connection on. Empty means the real ones, or in test mode the fake
	// this server runs.
	MpAPIURL  string `env:"MP_API_URL"`
	MpAuthURL string `env:"MP_AUTH_URL"`
}

const (
	mpAPIURL  = "https://api.mercadopago.com"
	mpAuthURL = "https://auth.mercadopago.com.br" // the .com one asks for the country first

	// FakeMercadoPagoPath is the fake that takes MercadoPago's place in test
	// mode, and SandboxMercadoPagoPath the one sandbox wallets use, on any
	// server.
	FakeMercadoPagoPath    = "/testmode/mercadopago"
	SandboxMercadoPagoPath = "/sandbox/mercadopago"

	stripeAPIURL     = "https://api.stripe.com"
	stripeConnectURL = "https://connect.stripe.com"
	// FakeStripePath is the fake Stripe of test mode. Sandbox wallets use
	// Stripe's own test mode instead.
	FakeStripePath = "/testmode/stripe"
)

// ErrProviderAddress stops the boot: money must never go through a fake, and
// a test must never reach a real provider.
var ErrProviderAddress = errors.New("the MP_*_URL and STRIPE_*_URL settings must be the providers' own addresses, and in TEST_MODE they must not be")

// ResolveProviders fills in the provider addresses that aren't set, and
// refuses ones that don't fit the mode.
func (c *Config) ResolveProviders() error {
	for _, address := range []struct {
		setting    *string
		real, fake string
	}{
		{&c.MpAPIURL, mpAPIURL, c.LocalURL() + FakeMercadoPagoPath},
		{&c.MpAuthURL, mpAuthURL, c.APIURL + FakeMercadoPagoPath},
		{&c.StripeAPIURL, stripeAPIURL, c.LocalURL() + FakeStripePath},
		{&c.StripeConnectURL, stripeConnectURL, c.LocalURL() + FakeStripePath},
	} {
		if *address.setting == "" {
			*address.setting = address.real
			if c.TestMode {
				*address.setting = address.fake
			}
		}
		if (*address.setting == address.real) == c.TestMode {
			return ErrProviderAddress
		}
	}
	return nil
}

// SandboxMercadoPago is the app sandbox wallets connect to, on the fake this
// server runs. Its secrets are made from the encryption key: they only have to
// be hard to guess.
func (c *Config) SandboxMercadoPago() MercadoPagoConfig {
	secret := func(name string) string {
		sum := sha256.Sum256([]byte(name + ":" + c.EncryptionKey))
		return hex.EncodeToString(sum[:])
	}
	return MercadoPagoConfig{
		MpClientID: "sandbox", MpClientSecret: secret("sandbox-client"), MpWebhookSecret: secret("sandbox-webhook"),
		MpRedirectURI: c.MpRedirectURI,
		MpAPIURL:      c.LocalURL() + SandboxMercadoPagoPath, MpAuthURL: c.APIURL + SandboxMercadoPagoPath,
	}
}

// LocalURL is this server as it reaches itself.
func (c *Config) LocalURL() string { return "http://localhost:" + c.Port }
