package app

import (
	"uuid"

	"Informd/internal/storage"

	"github.com/TrieOH/ts/kit/backend/identityx"
	libconfig "github.com/TrieOH/ts/kit/config"
)

type Config struct {
	libconfig.Server
	libconfig.CORS

	IdentityX identityx.Config
	// LegalAcceptanceRequired refuses people who missed the deadline to accept
	// the terms or the privacy policy. Turn it on together with IdentityX's.
	LegalAcceptanceRequired bool `env:"LEGAL_ACCEPTANCE_REQUIRED" envDefault:"false"`

	Postgres libconfig.Postgres `envPrefix:"INFORMD_"`
	SMTP     libconfig.SMTP
	Jobs     libconfig.Jobs
	Storage  storage.Config

	// EncryptionKey makes the codes that stand for people and seals what must
	// not be read in the database.
	EncryptionKey string `env:"ENCRYPTION_KEY,required"`

	// StaffIDs are the accounts of Informd's staff, who can block forms, and
	// StaffEmail is who hears of a reported one.
	StaffIDs   []uuid.UUID `env:"STAFF_IDS"`
	StaffEmail string      `env:"STAFF_EMAIL,required"`

	// WebhookTrustedHosts are internal addresses webhooks may go to (names, IPs
	// and CIDRs, with commas). Without any, they only go to public ones.
	WebhookTrustedHosts string `env:"WEBHOOK_TRUSTED_HOSTS"`

	// AppURL is the website, where emails point to.
	AppURL string `env:"APP_URL,required"`
}
