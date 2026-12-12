package config

import (
	"github.com/TrieOH/ts/kit/backend/identityx"
	libconfig "github.com/TrieOH/ts/kit/config"
)

type Config struct {
	libconfig.Server
	libconfig.CORS

	IdentityX identityx.Config

	Postgres libconfig.Postgres `envPrefix:"INFORMD_"`

	// Feature fields
	AppURL string `env:"APP_URL,required"`
}
