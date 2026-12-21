// Package clientinfo says who a request came from: the client's IP and user
// agent, for whatever stores them (the audit log, terms acceptances).
//
// The IP is the one the kit resolved into r.RemoteAddr (ADR-0029): what the
// edge or a trusted front named, else the peer. Nothing here, or in a
// feature, reads a header for it. The user agent is whatever the client
// claims, so it's a hint and never proof.
package clientinfo

import (
	"context"
	"net/http"
	"net/netip"
	"strings"
	"unicode"
)

// maxUserAgent bounds what is stored of a user agent, in runes.
const maxUserAgent = 512

// workerEgress is the address Cloudflare puts in CF-Connecting-IP when a
// Worker of another zone makes the request. It's a front calling for its
// user without the client IP secret, so the user's address is unknown.
//
// https://developers.cloudflare.com/fundamentals/reference/http-headers/#cf-connecting-ip-in-worker-subrequests
var workerEgress = netip.MustParseAddr("2a06:98c0:3600::103")

// Info is the client of a request. A field is nil when it isn't known,
// which is also what code outside a request (boot, a job) sees.
type Info struct {
	IP        *string
	UserAgent *string
}

type infoKey struct{}

// Middleware puts the request's client on the context. It runs after the
// kit's own middlewares, which resolve the IP.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := Info{IP: address(r.RemoteAddr), UserAgent: userAgent(r.UserAgent())}
		next.ServeHTTP(w, r.WithContext(With(r.Context(), info)))
	})
}

// With puts info on the context, as Middleware does.
func With(ctx context.Context, info Info) context.Context {
	return context.WithValue(ctx, infoKey{}, info)
}

// From is the client of the request ctx belongs to.
func From(ctx context.Context) Info {
	info, _ := ctx.Value(infoKey{}).(Info)
	return info
}

func address(remoteAddr string) *string {
	ip, err := netip.ParseAddr(remoteAddr)
	if err != nil {
		ap, err := netip.ParseAddrPort(remoteAddr)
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
