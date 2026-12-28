package app

import (
	"fmt"
	"net/http"
	"strings"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/setup"

	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/httpserver"
)

// guards are the middlewares IdentityX adds to the chains the spec makes, in
// order: the setup guard goes ahead of authentication, the others after it.
func guards(st *setup.State, queries *db.DB, legal legalChecker, auths httpserver.Authenticators) []httpserver.Guard {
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
			With: passwordSetupGate(queries),
			// What a human without a password may still use (ADR-0027):
			// setting the password, reading who it is (has_password tells the
			// client to prompt), and ending or refreshing its sessions. Taking
			// its data and leaving stay open too: setting a password asks for
			// the legal documents, and nobody has to accept those to leave
			// (ADR-0031).
			Except: []string{"postSetPassword", "getIntrospect", "postLogout", "postLogoutAll", "postRefresh", "getMyDataExport", "postDeactivate"},
		},
		{
			Name: "legal gate",
			With: legalAcceptanceGate(legal),
			// What a human who missed a legal deadline may still use
			// (ADR-0031): seeing what to accept and accepting it, reading who
			// it is, ending or refreshing its sessions, taking its data and
			// leaving. Reading the documents is public. postSetPassword asks
			// for the acceptance itself, and an account without a password
			// can't use the others.
			Except: []string{
				"getMyLegalDocuments",
				"acceptPlatformLegalDocument",
				"acceptProjectLegalDocument",
				"postSetPassword",
				"getIntrospect",
				"postLogout",
				"postLogoutAll",
				"postRefresh",
				"getMyDataExport",
				"postDeactivate",
			},
		},
		{
			// Public routes that take a caller (Bearer JWT or X-API-Key), who
			// may then read private profiles. It comes after the
			// gates, so public reads stay open to a caller they hold.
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
