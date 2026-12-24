package app

import (
	"fmt"
	"net/http"
	"strings"

	"IdentityX/errs"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/setup"
	"IdentityX/internal/sqlc"

	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/httpserver"
)

// guards are the middlewares IdentityX adds to the chains the spec makes, in
// order: the setup guard goes ahead of authentication, the others after it.
func guards(st *setup.State, db *sqlc.DB, auths httpserver.Authenticators) []httpserver.Guard {
	return []httpserver.Guard{
		{
			Name:   "setup guard",
			With:   setupGuard(st),
			Before: true,
			// These two check the setup state themselves.
			Except: []string{"getSetup", "postSetup"},
		},
		{
			// It sees the caller; a public route has none and passes.
			Name: "password setup gate",
			With: passwordSetupGate(db),
			// What a human without a password may still use (ADR-0027):
			// setting the password, reading who it is (has_password tells the
			// client to prompt), and ending or refreshing its sessions.
			Except: []string{"postSetPassword", "getIntrospect", "postLogout", "postLogoutAll", "postRefresh"},
		},
		{
			// Public routes that take a caller (Bearer JWT or X-API-Key), who
			// may then read private profiles. It comes after the password
			// gate, so public reads stay open to a caller without a password.
			Name: "optional auth",
			With: optionalAuth(auths),
			Only: []string{
				"getProfileByHandle",
				"listPublicOrgProjects",
				"getPlatformProfile",
				"getProjectProfile",
				"batchGetProjectProfiles",
				"batchGetPlatformProfiles",
			},
		},
	}
}

// setupGuard refuses every request until setup has completed.
func setupGuard(st *setup.State) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			done, err := st.Check(r.Context())
			if err != nil {
				httpserver.WriteError(w, r, fmt.Errorf("%w: %w", errs.ErrSetupCheckFailed, err))
				return
			}
			if !done {
				httpserver.WriteError(w, r, errs.ErrSetupRequired)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// optionalAuth authenticates when valid credentials are present and silently
// falls back to anonymous otherwise. X-API-Key takes precedence over Bearer
// (an invalid API key does not fall back to Bearer). It also lets the
// operation keep a private view out of the shared edge cache.
func optionalAuth(auths httpserver.Authenticators) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := cachetags.WithNoStore(r.Context(), func() {
				w.Header().Set("Cache-Control", httpcache.Private)
			})
			if key := r.Header.Get("X-API-Key"); key != "" && auths.APIKey != nil {
				authed, err := auths.APIKey(ctx, key)
				if err == nil {
					ctx = authed
				}
			} else if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok && token != "" && auths.JWT != nil {
				authed, err := auths.JWT(ctx, token)
				if err == nil {
					ctx = authed
				}
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
