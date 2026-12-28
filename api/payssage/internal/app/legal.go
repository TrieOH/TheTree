package app

import (
	"net/http"
	"payssage/gen/errs"

	"github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/httpserver"
)

// guardLegal refuses people who missed a legal deadline, when that's on. They
// can still take their data and leave, and nobody leaves while they own an
// organization, so handing it over or deleting it stays open too.
func guardLegal(chains map[string][]func(http.Handler) http.Handler, required bool) error {
	if !required {
		return nil
	}
	return httpserver.AddGuards(chains, identityx.LegalGuard(errs.ErrLegalAcceptanceOverdue,
		"previewClosing", "closeAccount", "exportPayments", "exportSellers",
		"listOrganizations", "offerOrganization", "previewOrganizationDeletion", "deleteOrganization",
	))
}
