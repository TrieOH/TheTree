package clientinfo

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/TrieOH/ts/kit/httpserver"
)

// through sends a request over the real router stack, as production does.
func through(t *testing.T, cfg httpserver.Config, remote string, headers map[string]string) Info {
	t.Helper()
	cfg.AppName = "identityx"
	cfg.RateLimit.Disabled = true
	mux, handler := httpserver.NewRouter(cfg)
	var got Info
	mux.With(Middleware).Get("/x", func(_ http.ResponseWriter, r *http.Request) { got = From(r.Context()) })
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", http.NoBody)
	req.RemoteAddr = remote
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	handler.ServeHTTP(httptest.NewRecorder(), req)
	return got
}

func TestClientIP(t *testing.T) {
	const secret = "a-shared-secret-of-32-characters"
	edge := httpserver.Config{ClientIPHeader: "CF-Connecting-IP", ClientIPSecret: secret}
	for name, tc := range map[string]struct {
		cfg     httpserver.Config
		headers map[string]string
		want    string // empty: unknown
	}{
		"the edge names it": {edge, map[string]string{"CF-Connecting-IP": "203.0.113.7"}, "203.0.113.7"},
		"forwarding headers a client can send are ignored": {edge, map[string]string{
			"CF-Connecting-IP": "203.0.113.7", "X-Forwarded-For": "6.6.6.6", "X-Real-IP": "6.6.6.6", "True-Client-IP": "6.6.6.6",
		}, "203.0.113.7"},
		"X-Client-IP without the secret is ignored": {edge, map[string]string{
			"CF-Connecting-IP": "203.0.113.7", "X-Client-IP": "6.6.6.6",
		}, "203.0.113.7"},
		"X-Client-IP with a wrong secret is ignored": {edge, map[string]string{
			"CF-Connecting-IP": "203.0.113.7", "X-Client-IP": "6.6.6.6", "X-Client-IP-Secret": "guess",
		}, "203.0.113.7"},
		"a trusted front names its user": {edge, map[string]string{
			"CF-Connecting-IP": "2a06:98c0:3600::103", "X-Client-IP": "198.51.100.4", "X-Client-IP-Secret": secret,
		}, "198.51.100.4"},
		"a front without the secret leaves it unknown": {edge, map[string]string{
			"CF-Connecting-IP": "2a06:98c0:3600::103",
		}, ""},
		"no proxy: the peer": {httpserver.Config{ClientIPHeader: "none"}, map[string]string{
			"CF-Connecting-IP": "6.6.6.6",
		}, "192.0.2.1"},
	} {
		t.Run(name, func(t *testing.T) {
			got := through(t, tc.cfg, "192.0.2.1:5555", tc.headers).IP
			switch {
			case tc.want == "" && got != nil:
				t.Fatalf("IP = %q, want unknown", *got)
			case tc.want != "" && (got == nil || *got != tc.want):
				t.Fatalf("IP = %v, want %q", got, tc.want)
			}
		})
	}
}

func TestUserAgentIsStorable(t *testing.T) {
	raw := "Mozilla\x00/5.0\xff " + strings.Repeat("é", 600)
	got := userAgent(raw)
	if got == nil || strings.ContainsRune(*got, 0) || !utf8.ValidString(*got) || len([]rune(*got)) != maxUserAgent {
		t.Fatalf("user agent not cleaned: %v", got)
	}
	if userAgent("") != nil {
		t.Fatal("an absent user agent must be nil")
	}
}
