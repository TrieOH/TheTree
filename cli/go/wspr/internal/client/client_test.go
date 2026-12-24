package client

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"trieoh.com/wspr/internal/models"
	"trieoh.com/wspr/servicekey"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// wsprAPI answers a bundle for raw after failing with each status in turn.
func wsprAPI(t *testing.T, raw string, secrets map[string]string, failures ...int) (url string, calls *atomic.Int32) {
	t.Helper()
	key, err := servicekey.Derive(raw)
	require.NoError(t, err)
	calls = new(atomic.Int32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := int(calls.Add(1))
		dump, _ := io.ReadAll(r.Body)
		for _, values := range r.Header {
			for _, v := range values {
				dump = append(dump, v...)
			}
		}
		assert.NotContains(t, r.URL.String()+string(dump), raw, "the service key was sent")
		assert.Equal(t, key.Lookup, r.Header.Get("X-API-Key"))
		if n <= len(failures) {
			w.WriteHeader(failures[n-1])
			_, _ = io.WriteString(w, `{"detail":"no luck"}`)
			return
		}
		id := uuid.New()
		sealed, err := servicekey.Seal(key.BundleKey, id, 3, secrets)
		assert.NoError(t, err)
		_ = json.NewEncoder(w).Encode(models.Bundle{KeyID: id, Version: 3, Ciphertext: sealed})
	}))
	t.Cleanup(server.Close)
	return server.URL, calls
}

func TestFetchWaitsForAColdWSPR(t *testing.T) {
	raw := servicekey.New()
	url, calls := wsprAPI(t, raw, map[string]string{"A": "1"}, 503, 429)
	warnings := 0
	secrets, err := FetchSecrets(t.Context(), url, raw, 10*time.Second, func(error) { warnings++ })
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"A": "1"}, secrets)
	assert.Equal(t, int32(3), calls.Load())
	assert.Equal(t, 1, warnings)
}

func TestFetchFailsAtOnceOnARefusedKey(t *testing.T) {
	raw := servicekey.New()
	url, calls := wsprAPI(t, raw, nil, 401)
	_, err := FetchSecrets(t.Context(), url, raw, time.Minute, func(error) { t.Error("it waited") })
	require.EqualError(t, err, "no luck")
	assert.Equal(t, int32(1), calls.Load())
}

func TestFetchGivesUpAndSaysWhy(t *testing.T) {
	raw := servicekey.New()
	url, _ := wsprAPI(t, raw, nil, 500, 500, 500, 500, 500, 500)
	_, err := FetchSecrets(t.Context(), url, raw, 600*time.Millisecond, func(error) {})
	require.ErrorContains(t, err, "gave up")
	require.ErrorContains(t, err, "no luck")

	_, err = FetchSecrets(t.Context(), "http://127.0.0.1:1", raw, 300*time.Millisecond, func(error) {})
	require.ErrorContains(t, err, "connection refused")
}

func TestFetchRefusesAMalformedKeyBeforeCalling(t *testing.T) {
	_, err := FetchSecrets(t.Context(), "http://127.0.0.1:1", "nope", time.Minute, func(error) { t.Error("it called") })
	require.ErrorIs(t, err, servicekey.ErrMalformed)
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("followed the redirect") }))
	defer elsewhere.Close()
	server := httptest.NewServer(http.RedirectHandler(elsewhere.URL, http.StatusTemporaryRedirect))
	defer server.Close()

	_, err := FetchSecrets(t.Context(), server.URL, servicekey.New(), time.Minute, func(error) {})
	require.Error(t, err)
	require.Error(t, Client{URL: server.URL, Token: "x"}.Call(t.Context(), http.MethodGet, "/me", nil, nil))
}

func TestPlainHTTPIsOnlyForThisMachine(t *testing.T) {
	for url, safe := range map[string]bool{
		"https://wspr.example.com": true, "http://localhost:8084": true, "http://127.0.0.1:8084": true, "http://[::1]:8084": true,
		"http://wspr.example.com": false, "http://10.0.0.5": false, "http://localhost.example.com": false,
	} {
		assert.Equal(t, safe, CheckSafe(url) == nil, url)
	}
	t.Setenv("WSPR_ALLOW_HTTP", "1")
	assert.NoError(t, CheckSafe("http://10.0.0.5"))
}

func TestNormalizeURL(t *testing.T) {
	got, err := NormalizeURL(" https://WSPR.example.com/ ")
	require.NoError(t, err)
	assert.Equal(t, "https://wspr.example.com", got)
	for _, bad := range []string{"", "wspr.example.com", "ftp://x", "https://", "https://u:p@x", "https://x?y=1"} {
		_, err := NormalizeURL(bad)
		assert.Error(t, err, bad)
	}
}
