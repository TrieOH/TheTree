package app

import (
	"context"
	"fmt"
	"net/http"
	"uuid"

	"IdentityX/errs"
	"IdentityX/models"
	"IdentityX/ports"

	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/openapispec"
)

// passwordSetupAllowlist are the authenticated routes a human without a
// password may still use (ADR-0027): setting the password, reading who it
// is (has_password tells the client to prompt), and ending or refreshing
// its sessions. Taking its data and leaving stay open too: setting a
// password asks for the legal documents, and nobody has to accept those to
// leave (ADR-0031).
var passwordSetupAllowlist = []string{
	"postSetPassword",
	"getIntrospect",
	"postLogout",
	"postLogoutAll",
	"postRefresh",
	"getMyDataExport",
	"postDeactivate",
}

// passwordChecker answers whether the actor has a password now.
type passwordChecker func(ctx context.Context, actorID uuid.UUID) (bool, error)

// actorHasPassword is the gate's re-check against the actor row.
func actorHasPassword(actors ports.ActorRepo) passwordChecker {
	return func(ctx context.Context, actorID uuid.UUID) (bool, error) {
		actor, err := actors.GetByID(ctx, actorID)
		if err != nil {
			return false, err
		}
		return actor.PasswordHash != nil, nil
	}
}

// gatePasswordSetup puts the password-setup gate on every operation's chain
// but the allowlisted ones. It runs after authentication (appended), so it
// sees the caller; a public route has none and passes. Call it before
// attachOptionalAuth: an optional-auth route's identity is set after the
// gate, so public reads stay open to a caller without a password. A renamed
// allowlisted route fails boot.
func gatePasswordSetup(chains map[string][]func(http.Handler) http.Handler, check passwordChecker) error {
	return gateOperations(chains, "password setup gate", passwordSetupAllowlist, passwordSetupGate(check))
}

// gateOperations appends gate to every operation's chain but the allowed
// ones, which must all exist.
func gateOperations(chains map[string][]func(http.Handler) http.Handler, name string, allowed []string, gate func(http.Handler) http.Handler) error {
	skip := make(map[string]bool, len(allowed))
	for _, id := range allowed {
		generated := openapispec.GeneratedID(id)
		if _, ok := chains[generated]; !ok {
			return fmt.Errorf("%s: operation %q not found in the spec", name, id)
		}
		skip[generated] = true
	}
	for id, chain := range chains {
		if !skip[id] {
			chains[id] = append(chain, gate)
		}
	}
	return nil
}

// passwordSetupGate refuses a human whose token says it had no password
// with 403 password-setup-required. The token carries the flag, so every
// other caller passes without a database read; only a flagged token
// re-reads the actor, which lets a password set since (on another device,
// before this token is refreshed) through at once. Service and machine
// actors, and API keys, are never flagged.
func passwordSetupGate(check passwordChecker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ident, err := models.RequireIdentity(r.Context())
			if err != nil || !ident.NeedsPasswordSetup() {
				next.ServeHTTP(w, r)
				return
			}
			has, err := check(r.Context(), ident.Sub.ID)
			if err != nil {
				httpserver.WriteError(w, r, err)
				return
			}
			if !has {
				httpserver.WriteError(w, r, errs.ErrPasswordSetupRequired)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
