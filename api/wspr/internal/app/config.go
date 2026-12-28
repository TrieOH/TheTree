package app

import (
	"wspr/internal/features/secrets"

	libconfig "github.com/TrieOH/ts/kit/config"
)

// Config is WSPR's configuration, read from the environment (.example.env lists
// every variable).
type Config struct {
	libconfig.Server
	libconfig.CORS

	Postgres libconfig.Postgres `envPrefix:"WSPR_"`

	// notEmpty: a blank WSPR_ROOT_KEY= passes required and would skip RootKey's checks.
	RootKey secrets.RootKey `env:"WSPR_ROOT_KEY,required,notEmpty"`
}
