package config

import (
	"errors"
	"testing"
)

// A real payment never reaches a fake, and a test never reaches MercadoPago.
func TestResolveProviders(t *testing.T) {
	for name, c := range map[string]struct {
		test      bool
		api, auth string
		want      error
	}{
		"production, nothing set":  {false, "", "", nil},
		"production, one fake":     {false, "http://fake", "", ErrProviderAddress},
		"production, fake consent": {false, "", "http://fake", ErrProviderAddress},
		"test, nothing set":        {true, "", "", nil},
		"test, its own fake":       {true, "http://fake", "http://fake", nil},
		"test, the real API":       {true, mpAPIURL, "", ErrProviderAddress},
		"test, the real consent":   {true, "", mpAuthURL, ErrProviderAddress},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := Config{TestMode: c.test, MpAPIURL: c.api, MpAuthURL: c.auth}
			err := cfg.ResolveProviders()
			if !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
		})
	}
}
