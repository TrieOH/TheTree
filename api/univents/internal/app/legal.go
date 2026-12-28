package app

import (
	"net/http"
	"univents/gen/errs"

	"github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/httpserver"
)

// guardLegal refuses people who missed a legal deadline, when that's on. No
// route stays open: they take their data and close their account in IdentityX.
func guardLegal(chains map[string][]func(http.Handler) http.Handler, required bool) error {
	if !required {
		return nil
	}
	return httpserver.AddGuards(chains, identityx.LegalGuard(errs.ErrLegalAcceptanceOverdue))
}
