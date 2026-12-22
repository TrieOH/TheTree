package authn

import (
	"testing"
	"uuid"

	"IdentityX/internal/features/legal_documents"
	"IdentityX/models"
	"IdentityX/ports"

	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

func testActor() models.Actor {
	email := "actor@trieoh.com"
	return models.Actor{ID: uuid.New(), Email: &email, Type: models.HumanActorType}
}

// newTestLegal builds the legal documents operations over per-test mockio
// repos: unstubbed, no document is published and nothing is asked for.
func newTestLegal(t *testing.T, ctrl *matchers.MockController) *legal_documents.Operations {
	t.Helper()
	return legal_documents.New(legal_documents.Deps{
		Legal:         mock.Mock[ports.LegalRepo](ctrl),
		Projects:      mock.Mock[ports.ProjectRepo](ctrl),
		Actors:        mock.Mock[ports.ActorRepo](ctrl),
		PlatformRoles: mock.Mock[ports.PlatformRolesRepo](ctrl),
	})
}
