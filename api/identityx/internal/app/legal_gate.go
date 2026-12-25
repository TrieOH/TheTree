package app

import (
	"context"
	"net/http"
	"time"
	"uuid"

	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpserver"
)

// legalChecker answers an error when the actor still has a document in
// effect to accept.
type legalChecker func(ctx context.Context, actorID uuid.UUID) error

// legalAcceptanceGate refuses a human who hasn't accepted a legal document
// in effect with 403 legal-acceptance-overdue. The token carries the
// deadline, so the gate holds a token signed before it, and nobody else
// costs a database read. Past the deadline the account is read again, which
// lets through at once who accepted since, on any device, and whoever a
// withdrawal freed.
func legalAcceptanceGate(check legalChecker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ident, err := models.RequireIdentity(r.Context())
			if err != nil || !ident.LegalAcceptanceOverdue(time.Now()) {
				next.ServeHTTP(w, r)
				return
			}
			err = check(r.Context(), ident.Sub.ID)
			if err != nil {
				httpserver.WriteError(w, r, err)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
