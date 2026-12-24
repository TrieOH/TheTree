package main

import (
	"strings"
	"testing"

	"wspr/internal/config"

	"github.com/caarlos0/env/v11"
	"github.com/stretchr/testify/require"
)

// What the wspr-server guide says to set is enough.
func TestDefaults(t *testing.T) {
	for name, value := range map[string]string{
		"WSPR_ROOT_KEY":          strings.Repeat("ab", 32),
		"WSPR_POSTGRES_HOST":     "localhost",
		"WSPR_POSTGRES_DB":       "wspr",
		"WSPR_POSTGRES_USER":     "wspr",
		"WSPR_POSTGRES_PASSWORD": "x",
		"API_URL":                "https://wspr.example.com",
		"CLIENT_IP_HEADER":       "X-Real-IP",
		"APP_NAME":               "",
		"CORS_ALLOWED_ORIGINS":   "",
		"CORS_ALLOWED_HEADERS":   "",
	} {
		t.Setenv(name, value)
	}
	require.NoError(t, setDefaults())
	cfg, err := env.ParseAs[config.Config]()
	require.NoError(t, err)
	require.Equal(t, "WSPR", cfg.AppName)
	require.Equal(t, "https://wspr.example.com", cfg.AllowedOrigins)
	require.Equal(t, "Content-Type,X-Request-ID,Authorization,X-API-Key", cfg.AllowedHeaders)

	t.Setenv("CORS_ALLOWED_ORIGINS", "https://app.example.com")
	require.NoError(t, setDefaults())
	cfg, err = env.ParseAs[config.Config]()
	require.NoError(t, err)
	require.Equal(t, "https://app.example.com", cfg.AllowedOrigins)
}
