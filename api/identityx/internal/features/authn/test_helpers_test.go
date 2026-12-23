package authn

import (
	"testing"
	"uuid"

	"IdentityX/internal/authz"
	"IdentityX/internal/emails"
	"IdentityX/internal/features/tos"
	"IdentityX/models"
	"IdentityX/ports"

	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

func testActor() models.Actor {
	email := new("actor@trieoh.com")
	return models.Actor{ID: uuid.New(), Email: email, Type: models.HumanActorType}
}

// newTestTosOps builds a tos operations over per-test mockio repos. Tests
// that never touch registration flow through it untouched: unstubbed
// mockio calls resolve to "no terms" (v0).
func newTestTosOps(t *testing.T, ctrl *matchers.MockController) *tos.Operations {
	t.Helper()
	return tos.New(tos.Deps{
		Tos:      mock.Mock[ports.TosRepo](ctrl),
		Projects: mock.Mock[ports.ProjectRepo](ctrl),
		Actors:   mock.Mock[ports.ActorRepo](ctrl),
		Authz:    authz.New(mock.Mock[ports.OrganizationRepo](ctrl), mock.Mock[ports.ProjectRepo](ctrl), mock.Mock[ports.PlatformRolesRepo](ctrl)),
		Notifier: emails.NewTosNotifier(mock.Mock[emails.Enqueuer](ctrl)),
	})
}
