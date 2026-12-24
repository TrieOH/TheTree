package app

import (
	"net/http"

	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpserver"
)

// passwordSetupGate refuses a human whose token says it had no password
// with 403 password-setup-required. The token carries the flag, so every
// other caller passes without a database read; only a flagged token
// re-reads the actor, which lets a password set since (on another device,
// before this token is refreshed) through at once. Service and machine
// actors, and API keys, are never flagged.
func passwordSetupGate(db *sqlc.DB) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ident, err := models.RequireIdentity(r.Context())
			if err != nil || !ident.NeedsPasswordSetup() {
				next.ServeHTTP(w, r)
				return
			}
			actor, err := db.GetActorByID(r.Context(), ident.Sub.ID)
			if err != nil {
				httpserver.WriteError(w, r, err)
				return
			}
			if actor.PasswordHash == nil {
				httpserver.WriteError(w, r, errs.ErrPasswordSetupRequired)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
