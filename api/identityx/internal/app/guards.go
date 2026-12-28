package app

import (
	"net/http"
	"strings"

	"IdentityX/internal/features/authn"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/features/sessions"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/httpserver"
)

// chains are what runs before each operation: what its spec asks for, and then
// the guards.
func (f *Features) chains(d *backend.Deps, p *parts, setup *authn.State) (map[string][]func(http.Handler) http.Handler, error) {
	auths := sessions.Authenticators(f.Sessions.Tokens, f.APIKeys)
	primitives := auths.Primitives()
	primitives.Scopes = p.authz.ScopeCheckers()
	chains, err := d.Chains(primitives)
	if err != nil {
		return nil, err
	}
	err = httpserver.AddGuards(chains, f.guards(p, setup, auths)...)
	if err != nil {
		return nil, err
	}
	// After the guards: the data access token gets its own way in to the two
	// routes that take it, past them.
	return chains, sessions.AcceptDataAccess(chains, sessions.DataAccess(p.actionTokens, f.Sessions.Tokens, p.db))
}

// OptionalAuth are the public routes that take a caller (Bearer JWT or
// X-API-Key), who may then read private profiles.
var OptionalAuth = []string{
	"getProfileByHandle",
	"listPublicOrgProjects",
	"getPlatformProfile",
	"getProjectProfile",
	"batchGetProjectProfiles",
	"batchGetPlatformProfiles",
}

// guards are the middlewares IdentityX adds to the chains the spec makes, in
// order: the setup guard goes ahead of authentication, the others after it.
func (f *Features) guards(p *parts, setup *authn.State, auths httpserver.Authenticators) []httpserver.Guard {
	return []httpserver.Guard{
		{
			Name:   "setup guard",
			With:   setup.Guard(),
			Before: true,
			// These two check the setup state themselves.
			Except: []string{"getSetup", "postSetup"},
		},
		{
			// It sees the caller; a public route has none and passes.
			Name:   "password setup gate",
			With:   authn.PasswordSetupGate(p.db),
			Except: authn.OpenWithoutPassword,
		},
		{
			Name:   "legal gate",
			With:   f.LegalDocuments.Gate(),
			Except: legal_documents.OpenPastDeadline,
		},
		{
			// It comes after the gates, so public reads stay open to a caller
			// they hold.
			Name: "optional auth",
			With: optionalAuth(auths),
			Only: OptionalAuth,
		},
	}
}

// optionalAuth authenticates when valid credentials are present and silently
// falls back to anonymous otherwise. X-API-Key takes precedence over Bearer
// (an invalid API key does not fall back to Bearer).
func optionalAuth(auths httpserver.Authenticators) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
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
