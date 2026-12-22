package clientinfo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
	"uuid"

	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpserver"
)

// through sends a request over the real router stack, as production does, and
// returns the context its handler gets.
func through(t *testing.T, cfg httpserver.Config, remote string, headers map[string]string) context.Context {
	t.Helper()
	cfg.AppName = "identityx"
	cfg.RateLimit.Disabled = true
	mux, handler := httpserver.NewRouter(cfg)
	var got *http.Request
	mux.With(Middleware).Get("/x", func(_ http.ResponseWriter, r *http.Request) { got = r })
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", http.NoBody)
	req.RemoteAddr = remote
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	handler.ServeHTTP(httptest.NewRecorder(), req)
	return got.Context()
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
			got := From(through(t, tc.cfg, "192.0.2.1:5555", tc.headers), nil).IP
			switch {
			case tc.want == "" && got != nil:
				t.Fatalf("IP = %q, want unknown", *got)
			case tc.want != "" && (got == nil || *got != tc.want):
				t.Fatalf("IP = %v, want %q", got, tc.want)
			}
		})
	}
}

// A server's API key lets it name its users' IPs, in the key's scope only.
// The login limit counts by the same address.
func TestClientIPNamedWithAnAPIKey(t *testing.T) {
	mine, other := uuid.New(), uuid.New()
	keys := map[string]string{"project-key": mine.String(), "platform-key": models.PlatformKeyScope}
	cfg := httpserver.Config{
		ClientIPHeader: "CF-Connecting-IP",
		KeyProject: func(_ context.Context, raw string) (string, bool) {
			scope, ok := keys[raw]
			return scope, ok
		},
	}
	const server, user = "192.0.2.50", "198.51.100.4"
	for name, tc := range map[string]struct {
		key     string
		edge    string
		project *uuid.UUID
		want    string // empty: unknown
	}{
		"the project's own users":              {"project-key", server, &mine, user},
		"another project":                      {"project-key", server, &other, server},
		"IdentityX itself, with a project key": {"project-key", server, nil, server},
		"IdentityX itself, with its own key":   {"platform-key", server, nil, user},
		"a project, with a platform key":       {"platform-key", server, &mine, server},
		"a wrong key":                          {"guess", server, &mine, server},
		"a Worker of another zone":             {"project-key", "2a06:98c0:3600::103", &mine, user},
		"the same Worker, outside its project": {"project-key", "2a06:98c0:3600::103", &other, ""},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := through(t, cfg, "192.0.2.1:5555", map[string]string{
				"CF-Connecting-IP": tc.edge, "X-Client-IP": user, "X-Client-IP-Key": tc.key,
			})
			got := ""
			if ip := From(ctx, tc.project).IP; ip != nil {
				got = *ip
			}
			if got != tc.want {
				t.Fatalf("IP = %q, want %q", got, tc.want)
			}
			if limited := LimitKey(ctx, tc.project); got != "" && !strings.HasSuffix(limited, got) {
				t.Errorf("the limit counts by %q, the log says %q", limited, got)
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
