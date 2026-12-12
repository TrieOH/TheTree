package config

import (
	"lib/backend/identityx"
	libconfig "lib/config"
)

type Config struct {
	libconfig.Server
	libconfig.CORS

	IdentityX identityx.Config

	Postgres libconfig.Postgres `envPrefix:"INFORMD_"`

	// Feature fields
	AppURL string `env:"APP_URL,required"`
}
