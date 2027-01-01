package app

import (
	"errors"
	"fmt"
	"io/fs"
	"testing"
	"time"

	"IdentityX/internal/features/legal_documents"
	"lib/oauth"

	libconfig "github.com/TrieOH/ts/kit/config"
)

// Config is IdentityX's configuration, read from the environment (.example.env
// lists every variable).
type Config struct {
	libconfig.Server
	libconfig.CORS

	Postgres libconfig.Postgres `envPrefix:"IDX_"`
	SMTP     libconfig.SMTP
	Jobs     libconfig.Jobs

	// Server extras
	AppURL string `env:"APP_URL,required"`

	// Auth / crypto
	Issuer                string        `env:"ISSUER,required"`
	EncryptionKey         string        `env:"ENCRYPTION_KEY,required"`
	HmacSecret            string        `env:"HMAC_SECRET,required"`
	KeyLifetime           time.Duration `env:"IDENTITY_X_KEY_LIFETIME,required"`
	RotateKeysJobDuration time.Duration `env:"ROTATE_KEYS_JOB_DURATION,required"`

	// Platform-level OAuth logins (IdentityX's own login page). A provider
	// with an empty client id or secret is simply not offered.
	GoogleClientID     string `env:"GOOGLE_CLIENT_ID"`
	GoogleClientSecret string `env:"GOOGLE_CLIENT_SECRET"`
	GoogleRedirectURI  string `env:"GOOGLE_REDIRECT_URI"`
	GithubClientID     string `env:"GITHUB_CLIENT_ID"`
	GithubClientSecret string `env:"GITHUB_CLIENT_SECRET"`
	GithubRedirectURI  string `env:"GITHUB_REDIRECT_URI"`

	// OAuthAddresses is only for tests, where a local server answers for the
	// providers. No variable sets it, and outside of a test the app doesn't
	// start with it.
	OAuthAddresses map[string]oauth.Addresses

	// Tokens
	AccessTokenLifetime  time.Duration `env:"ACCESS_TOKEN_LIFETIME,required"`
	RefreshTokenLifetime time.Duration `env:"REFRESH_TOKEN_LIFETIME,required"`

	// LegalAcceptanceRequired refuses a sign-up or a first password that
	// misses the tick of a published legal document (ADR-0030), and blocks an
	// account that hasn't accepted a major in effect (ADR-0031). For projects
	// it requires the details and the project agreement of a new one, makes a
	// transfer wait for the new owner, and closes a project whose owner is
	// late with the agreement (ADR-0032). It stays off until every front
	// sends all of that; what is sent is checked and recorded either way.
	LegalAcceptanceRequired bool `env:"LEGAL_ACCEPTANCE_REQUIRED" envDefault:"false"`

	// LegalDocuments is only for tests, which start the app with the platform
	// documents of a later release. No variable sets it, and outside of a test
	// the app doesn't start with it: it publishes the ones in the binary.
	LegalDocuments fs.FS

	// ContactEmail is where people write to IdentityX itself: about a ban or
	// a warning, or for their data once a ban keeps them out (ADR-0033).
	ContactEmail string `env:"CONTACT_EMAIL" envDefault:"contact@trieoh.com"`

	// TurnstileSecretKey makes a report need a Cloudflare Turnstile token.
	// Without it there is no bot check, only the limit per address.
	TurnstileSecretKey string `env:"TURNSTILE_SECRET_KEY"`

	// Domain verification: the DNS-over-HTTPS (JSON) endpoint that looks
	// up challenge records.
	DomainDoHURL string `env:"DOMAIN_DOH_URL" envDefault:"https://cloudflare-dns.com/dns-query"`

	// Action tokens (email verify / password reset links)
	EmailVerifyTokenTTL time.Duration `env:"EMAIL_VERIFY_TOKEN_TTL" envDefault:"10m"`
	EmailResetTokenTTL  time.Duration `env:"EMAIL_RESET_TOKEN_TTL"  envDefault:"10m"`
}

// check refuses a rotation interval as long as a key's lifetime:
// rotation starts one interval before a key expires, so every run would
// rotate every key. It also refuses an access token that outlives a legal
// notice: one signed before a version was published would carry no deadline
// for it, and pass the legal gate after the deadline. And what is only for tests
// is refused outside of one.
func (cfg Config) check() error {
	if cfg.LegalDocuments != nil && !testing.Testing() {
		return errors.New("LegalDocuments is only for tests")
	}
	if cfg.OAuthAddresses != nil && !testing.Testing() {
		return errors.New("OAuthAddresses is only for tests")
	}
	if cfg.RotateKeysJobDuration >= cfg.KeyLifetime {
		return fmt.Errorf("ROTATE_KEYS_JOB_DURATION (%s) must be shorter than IDENTITY_X_KEY_LIFETIME (%s)",
			cfg.RotateKeysJobDuration, cfg.KeyLifetime)
	}
	if cfg.AccessTokenLifetime >= legal_documents.NoticePeriod {
		return fmt.Errorf("ACCESS_TOKEN_LIFETIME (%s) must be shorter than the notice of a legal document (%s)",
			cfg.AccessTokenLifetime, legal_documents.NoticePeriod)
	}
	return nil
}
