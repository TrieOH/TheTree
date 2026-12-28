package authn

import (
	"net/http"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpserver"
)

// OpenWithoutPassword is what a human without a password may still use
// (ADR-0027): setting the password, reading who it is (has_password tells the
// client to prompt), and ending or refreshing its sessions. Taking its data and
// leaving stay open too: setting a password asks for the legal documents, and
// nobody has to accept those to leave (ADR-0031).
var OpenWithoutPassword = []string{
	"postSetPassword", "getIntrospect", "postLogout", "postLogoutAll", "postRefresh", "getMyDataExport", "postDeactivate",
}

// PasswordSetupGate refuses a human whose token says it had no password
// with 403 password-setup-required. The token carries the flag, so every
// other caller passes without a database read; only a flagged token
// re-reads the actor, which lets a password set since (on another device,
// before this token is refreshed) through at once. Service and machine
// actors, and API keys, are never flagged.
func PasswordSetupGate(queries *db.DB) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ident, err := models.RequireIdentity(r.Context())
			if err != nil || !ident.NeedsPasswordSetup() {
				next.ServeHTTP(w, r)
				return
			}
			actor, err := queries.GetActorByID(r.Context(), ident.Sub.ID)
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
