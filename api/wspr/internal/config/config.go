// Package config is Wspr's configuration, read from the environment
// (.example.env lists every variable).
package config

import (
	libconfig "github.com/TrieOH/ts/kit/config"
)

type Config struct {
	libconfig.Server
	libconfig.CORS

	Postgres libconfig.Postgres `envPrefix:"WSPR_"`

	RootKey    string `env:"WSPR_ROOT_KEY,required"`
	EdgeURL    string `env:"WSPR_EDGE_URL"`
	EdgeSecret string `env:"WSPR_EDGE_SECRET"`
}
