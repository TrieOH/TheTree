// Package config is WSPR's configuration, read from the environment
// (.example.env lists every variable).
package config

import (
	libconfig "github.com/TrieOH/ts/kit/config"
)

type Config struct {
	libconfig.Server
	libconfig.CORS

	Postgres libconfig.Postgres `envPrefix:"WSPR_"`
}
