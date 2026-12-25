package oauth_providers

import (
	"errors"
	"testing"
	"time"

	"IdentityX/errs"
	"IdentityX/internal/testseed"
	"IdentityX/models"
)

// deactivated is an account linked to the provider's that left some time
// ago, with its personal project, and is now signing in.
func (f *fixture) deactivated(ago time.Duration) (*models.Actor, *models.Project) {
	f.t.Helper()
	actor := f.Actor("actor@trieoh.com")
	project := f.Project(actor, nil, "paused")
	f.identity(actor)
	left := time.Now().Add(-ago)
	f.Exec(`UPDATE actors SET deactivated_at = $2 WHERE id = $1`, actor.ID, left)
	f.Exec(`UPDATE projects SET deactivated_at = $2 WHERE id = $1`, project.ID, left)
	f.state(nil)
	return actor, project
}

func (f *fixture) paused(project *models.Project) bool {
	f.t.Helper()
	return testseed.Read[bool](f.World, `SELECT deactivated_at IS NOT NULL FROM projects WHERE id = $1`, project.ID)
}

func TestSignInReactivatesWithinGraceWindow(t *testing.T) {
	f := newFixture(t)
	actor, project := f.deactivated(5 * 24 * time.Hour)

	if got := f.signsIn(nil); got.ID != actor.ID || got.DeactivatedAt != nil {
		t.Fatalf("want the account back, got %+v", got)
	}
	if f.paused(project) {
		t.Fatal("the personal project is still paused")
	}
	if token := testseed.Read[string](f.World, `SELECT encrypted_access_token FROM actor_external_identities`); token == "old-token" {
		t.Fatal("the provider's new token wasn't kept")
	}
}

func TestSignInRejectsPastGraceWindow(t *testing.T) {
	f := newFixture(t)
	actor, project := f.deactivated(31 * 24 * time.Hour)

	_, err := f.callback()
	if !errors.Is(err, errs.ErrInvalidCredentials) {
		t.Fatalf("got %v, want ErrInvalidCredentials", err)
	}
	if f.Reload(actor).DeactivatedAt == nil || !f.paused(project) {
		t.Fatal("a refused sign-in brought the account back")
	}
}
