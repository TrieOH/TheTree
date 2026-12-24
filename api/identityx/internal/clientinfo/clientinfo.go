// Package clientinfo says who a request came from: the client's IP and user
// agent, for whatever stores them (the audit log, terms acceptances).
//
// The IP is the one the kit resolved (httpserver.ClientFrom, ADR-0029), and
// the login limit counts by the same one (LimitKey). Nothing here, or in a
// feature, reads a header for it.
//
// It depends on the scope: a server that sends its project's API key in
// X-Client-IP-Key names its user's IP, and that counts only for the users of
// that project. Everywhere else the IP is the address that made the call,
// which for our own website is the user's (the API Worker's Website
// entrypoint). Every function here takes that scope as a project id, nil for
// IdentityX itself.
//
// The user agent is whatever the client claims, so it's a hint and never
// proof.
package clientinfo

import (
	"context"
	"net/http"
	"net/netip"
	"strings"
	"unicode"
	"uuid"

	"github.com/TrieOH/ts/kit/httpserver"
)

// maxUserAgent bounds what is stored of a user agent, in runes.
const maxUserAgent = 512

// workerEgress is the address Cloudflare puts in CF-Connecting-IP when a
// Worker of another zone makes the request. It's a front calling for its
// user without its API key, so the user's address is unknown.
//
// https://developers.cloudflare.com/fundamentals/reference/http-headers/#cf-connecting-ip-in-worker-subrequests
var workerEgress = netip.MustParseAddr("2a06:98c0:3600::103")

// Info is the client of a request. A field is nil when it isn't known,
// which is also what code outside a request (boot, a job) sees.
type Info struct {
	IP        *string
	UserAgent *string
}

type userAgentKey struct{}

// Middleware keeps the request's user agent on the context. The kit's own
// middlewares keep the client.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), userAgentKey{}, userAgent(r.UserAgent()))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// With puts info on the context as a request from its IP would, for code
// that has no request.
func With(ctx context.Context, info Info) context.Context {
	var client httpserver.Client
	if info.IP != nil {
		client.Peer = *info.IP
	}
	return context.WithValue(httpserver.WithClient(ctx, client), userAgentKey{}, info.UserAgent)
}

// From is the client of the request ctx belongs to, acting in project's
// scope.
func From(ctx context.Context, project *uuid.UUID) Info {
	client := httpserver.ClientFrom(ctx)
	addr := client.Peer
	if client.Project != "" && client.Project == scope(project) { // as Client.Key
		addr = client.IP
	}
	agent, _ := ctx.Value(userAgentKey{}).(*string)
	return Info{IP: address(addr), UserAgent: agent}
}

// LimitKey is what to count the client by in a limit on project's scope. It
// stands for the same address as From, or for its /64 when that is IPv6.
func LimitKey(ctx context.Context, project *uuid.UUID) string {
	return httpserver.ClientFrom(ctx).Key(scope(project))
}

// scope names project as the kit's Client.Project does (api_keys.KeyProject).
// IdentityX itself has no keys, so no server can name an IP there.
func scope(project *uuid.UUID) string {
	if project == nil {
		return ""
	}
	return project.String()
}

func address(raw string) *string {
	ip, err := netip.ParseAddr(raw)
	if err != nil {
		ap, err := netip.ParseAddrPort(raw)
		if err != nil {
			return nil
		}
		ip = ap.Addr()
	}
	ip = ip.Unmap()
	if ip == workerEgress {
		return nil
	}
	return new(ip.String())
}

func userAgent(raw string) *string {
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(raw, ""))
	if clean == "" {
		return nil
	}
	if runes := []rune(clean); len(runes) > maxUserAgent {
		clean = string(runes[:maxUserAgent])
	}
	return &clean
}
