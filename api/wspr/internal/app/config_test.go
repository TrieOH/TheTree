package app

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"wspr/internal/features/secrets"

	"github.com/caarlos0/env/v11"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const rootKeySize = 32

var validRootKey = strings.Repeat("ab", rootKeySize)

func parse(rootKey string) (Config, error) {
	var cfg Config
	err := env.ParseWithOptions(&cfg, env.Options{Environment: map[string]string{
		"APP_NAME":               "WSPR",
		"API_URL":                "http://localhost:8084",
		"CORS_ALLOWED_ORIGINS":   "http://localhost:3000",
		"CORS_ALLOWED_HEADERS":   "Content-Type",
		"WSPR_POSTGRES_HOST":     "db",
		"WSPR_POSTGRES_DB":       "wspr",
		"WSPR_POSTGRES_USER":     "wspr",
		"WSPR_POSTGRES_PASSWORD": "wspr",
		"WSPR_ROOT_KEY":          rootKey,
	}})
	return cfg, err
}

func TestRootKeyIsRead(t *testing.T) {
	cfg, err := parse(validRootKey)
	require.NoError(t, err)
	assert.Equal(t, secrets.RootKey(bytes.Repeat([]byte{0xab}, rootKeySize)), cfg.RootKey)
}

func TestBadRootKeyStopsTheBoot(t *testing.T) {
	for name, value := range map[string]string{
		"empty, as copied from .example.env": "",
		"not hex":                            strings.Repeat("zz", rootKeySize),
		"too short":                          "abcdef",
		"too long":                           validRootKey + "ab",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := parse(value)
			require.Error(t, err)
			if value != "" {
				assert.NotContains(t, err.Error(), value)
			}
		})
	}
}

func TestRootKeyIsNeverPrinted(t *testing.T) {
	cfg, err := parse(validRootKey)
	require.NoError(t, err)

	var out bytes.Buffer
	fmt.Fprintf(&out, "%v %+v %#v %s %x", cfg, cfg, cfg, cfg.RootKey, cfg.RootKey)
	slog.New(slog.NewJSONHandler(&out, nil)).InfoContext(t.Context(), "key", slog.Any("root_key", cfg.RootKey))

	assert.NotContains(t, out.String(), validRootKey)
	assert.NotContains(t, out.String(), "171 171")
	assert.NotContains(t, out.String(), "0xab")
	assert.NotContains(t, out.String(), "q6urq6ur")
}
