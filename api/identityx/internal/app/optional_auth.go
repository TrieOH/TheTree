package app

import (
	"fmt"
	"net/http"
	"strings"

	"IdentityX/internal/cachetags"

	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/openapispec"
)

// optionalAuthOperations are public routes that accept optional caller
// authentication (Bearer JWT or X-API-Key) to authorize private profile reads
// and suppress shared edge caching on private views.
var optionalAuthOperations = []string{
	"getProfileByHandle",
	"listPublicOrgProjects",
	"getPlatformProfile",
	"getProjectProfile",
	"batchGetProjectProfiles",
	"batchGetPlatformProfiles",
}

// attachOptionalAuth appends optional authentication and private-cache override
// support to the public routes in optionalAuthOperations.
func attachOptionalAuth(chains map[string][]func(http.Handler) http.Handler, auths httpserver.Authenticators) error {
	mw := optionalAuthMiddleware(auths)
	for _, id := range optionalAuthOperations {
		generated := openapispec.GeneratedID(id)
		chain, ok := chains[generated]
		if !ok {
			return fmt.Errorf("optional auth: operation %q not found in the spec", id)
		}
		chains[generated] = append(chain, mw)
	}
	return nil
}

// optionalAuthMiddleware authenticates when valid credentials are present and
// silently falls back to anonymous otherwise. X-API-Key takes precedence over
// Bearer (an invalid API key does not fall back to Bearer).
func optionalAuthMiddleware(auths httpserver.Authenticators) func(http.Handler) http.Handler {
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
