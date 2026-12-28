package legal_documents

import (
	"net/http"
	"time"

	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpserver"
)

// OpenPastDeadline is what a human who missed a legal deadline may still use
// (ADR-0031): seeing what to accept and accepting it, reading who it is, ending
// or refreshing its sessions, taking its data and leaving. Reading the
// documents is public. postSetPassword asks for the acceptance itself, and an
// account without a password can't use the others.
var OpenPastDeadline = []string{
	"getMyLegalDocuments", "acceptPlatformLegalDocument", "acceptProjectLegalDocument",
	"postSetPassword", "getIntrospect", "postLogout", "postLogoutAll", "postRefresh", "getMyDataExport", "postDeactivate",
}

// Gate refuses a human who hasn't accepted a legal document
// in effect with 403 legal-acceptance-overdue. The token carries the
// deadline, so the gate holds a token signed before it, and nobody else
// costs a database read. Past the deadline the account is read again, which
// lets through at once who accepted since, on any device, and whoever a
// withdrawal freed.
func (o *Operations) Gate() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ident, err := models.RequireIdentity(r.Context())
			if err != nil || !ident.LegalAcceptanceOverdue(time.Now()) {
				next.ServeHTTP(w, r)
				return
			}
			err = o.CheckAccess(r.Context(), ident.Sub.ID)
			if err != nil {
				httpserver.WriteError(w, r, err)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
