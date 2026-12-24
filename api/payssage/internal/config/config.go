package config

import (
	"cmp"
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

	// EncryptionKey seals provider tokens in the database: 32 bytes, in hex.
	EncryptionKey string `env:"ENCRYPTION_KEY,required"`

	// UniventsKeySHA256 names the one IdentityX API key still accepted, until
	// Univents moves to a wallet key. Required, so a deploy can't cut
	// Univents off by forgetting it.
	UniventsKeySHA256 string `env:"UNIVENTS_KEY_SHA256,required"`
	// UniventsWalletID is the wallet that still gets what only Univents needs.
	UniventsWalletID uuid.UUID `env:"UNIVENTS_WALLET_ID"`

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
	MpClientID        string `env:"MP_CLIENT_ID,required"`
	MpClientSecret    string `env:"MP_CLIENT_SECRET,required"`
	MpAccessToken     string `env:"MP_ACCESS_TOKEN,required"`
	MpRedirectURI     string `env:"MP_REDIRECT_URI,required"`
	MpWebhookSecret   string `env:"MP_WEBHOOK_SECRET,required"`
	MpTestAccessToken string `env:"MP_TEST_ACCESS_TOKEN,required"`
	MpTestPublicKey   string `env:"MP_TEST_PUBLIC_KEY,required"`

	// MpAPIURL is MercadoPago's API, and MpAuthURL the site a seller approves
	// the connection on. Empty means the real ones, or in test mode the fake
	// this server runs.
	MpAPIURL  string `env:"MP_API_URL"`
	MpAuthURL string `env:"MP_AUTH_URL"`
}

const (
	mpAPIURL  = "https://api.mercadopago.com"
	mpAuthURL = "https://auth.mercadopago.com"

	// FakeMercadoPagoPath is the fake that takes MercadoPago's place in test
	// mode, and SandboxMercadoPagoPath the one sandbox wallets use, on any
	// server.
	FakeMercadoPagoPath    = "/testmode/mercadopago"
	SandboxMercadoPagoPath = "/sandbox/mercadopago"
)

// ErrProviderAddress stops the boot: money must never go through a fake, and
// a test must never reach the real provider.
var ErrProviderAddress = errors.New("MP_API_URL and MP_AUTH_URL must be MercadoPago's own addresses, and in TEST_MODE they must not be")

// ResolveProviders fills in the provider addresses that aren't set, and
// refuses ones that don't fit the mode.
func (c *Config) ResolveProviders() error {
	api, auth := mpAPIURL, mpAuthURL
	if c.TestMode {
		api, auth = c.LocalURL()+FakeMercadoPagoPath, c.APIURL+FakeMercadoPagoPath
	}
	c.MpAPIURL, c.MpAuthURL = cmp.Or(c.MpAPIURL, api), cmp.Or(c.MpAuthURL, auth)
	live := c.MpAPIURL == mpAPIURL && c.MpAuthURL == mpAuthURL
	fake := c.MpAPIURL != mpAPIURL && c.MpAuthURL != mpAuthURL
	if (c.TestMode && !fake) || (!c.TestMode && !live) {
		return ErrProviderAddress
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
		MpAccessToken: "sandbox", MpRedirectURI: c.MpRedirectURI,
		MpAPIURL: c.LocalURL() + SandboxMercadoPagoPath, MpAuthURL: c.APIURL + SandboxMercadoPagoPath,
	}
}

// LocalURL is this server as it reaches itself.
func (c *Config) LocalURL() string { return "http://localhost:" + c.Port }
