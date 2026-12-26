package oauth_providers

import (
	"errors"
	"strings"
	"testing"
	"time"

	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"
)

// ── Connect ──────────────────────────────────────────────────────────────

// ── Callback ─────────────────────────────────────────────────────────────

// assertSignsBackIn checks that a login with a linked account signs in to it
// and keeps the provider's new token.
func (f *fixture) assertSignsBackIn(actor *models.Actor) {
	f.t.Helper()
	f.identity(actor)
	accounts := f.accounts()
	if got := f.signsIn(actor.ProjectID); got.ID != actor.ID {
		f.t.Fatalf("signed in as %s, want %s", got.ID, actor.ID)
	}
	if n := f.accounts(); n != accounts {
		f.t.Fatalf("signing back in made %d accounts", n-accounts)
	}
	if token := testseed.Read[string](f.World, `SELECT encrypted_access_token FROM actor_external_identities`); token == "old-token" {
		f.t.Fatal("the provider's new token wasn't kept")
	}
}

func TestCallbackInvalidState(t *testing.T) {
	_, err := newFixture(t).callback()
	if !errors.Is(err, errs.ErrOAuthStateNotFound) {
		t.Fatalf("want bad request, got %v", err)
	}
}

func TestCallbackProviderMismatch(t *testing.T) {
	f := newFixture(t)
	f.state(nil, func(s *sqlc.CreateOAuthLoginStateParams) { s.Provider = models.GithubIdentityProvider })

	_, err := f.callback()
	if !errors.Is(err, errs.ErrOAuthStateMismatch) {
		t.Fatalf("want bad request, got %v", err)
	}
}

func TestCallbackExpiredState(t *testing.T) {
	f := newFixture(t)
	f.state(nil, func(s *sqlc.CreateOAuthLoginStateParams) { s.ExpiresAt = time.Now().Add(-time.Hour) })

	_, err := f.callback()
	if !errors.Is(err, errs.ErrOAuthStateExpired) {
		t.Fatalf("want bad request, got %v", err)
	}
}

func TestCallbackProviderRowDeletedMidFlight(t *testing.T) {
	f := newFixture(t)
	f.state(&f.project.ID)

	_, err := f.callback()
	if !errors.As(err, new(*errs.ProviderRemovedError)) {
		t.Fatalf("want bad request, got %v", err)
	}
	if !strings.Contains(err.Error(), "contact the project") {
		t.Fatalf("want friendly disabled message, got %q", err.Error())
	}
}

func TestCallbackDisabledBlocksNewSignup(t *testing.T) {
	f := newFixture(t)
	f.provider(false)
	f.state(&f.project.ID)
	accounts := f.accounts()

	_, err := f.callback()
	if !errors.As(err, new(*errs.ProviderDisabledError)) {
		t.Fatalf("want forbidden, got %v", err)
	}
	if n := f.accounts(); n != accounts {
		t.Fatal("a refused sign-up made an account")
	}
}

func TestCallbackDisabledAllowsExistingLogin(t *testing.T) {
	f := newFixture(t)
	f.provider(false)
	f.state(&f.project.ID)
	f.assertSignsBackIn(f.Actor("actor@acme.com", testseed.InProject(f.project.ID)))
}

// TestCallbackProjectLoginCreatesProjectActorWhenPlatformIdentityExists
// pins the scope bug: a Google account that only exists as a platform-level
// identity must NOT be reused by a project login. The scoped lookup misses
// (the platform row belongs to the NULL scope), so the callback registers a
// brand-new actor scoped to the project instead of hijacking the platform
// actor.
func TestCallbackProjectLoginCreatesProjectActorWhenPlatformIdentityExists(t *testing.T) {
	f := newFixture(t)
	onPlatform := f.Actor(providerEmail)
	f.identity(onPlatform)
	f.provider(true)
	f.state(&f.project.ID)

	actor := f.signsIn(&f.project.ID)
	if actor.ID == onPlatform.ID || actor.ProjectID == nil || *actor.ProjectID != f.project.ID {
		t.Fatalf("project login must create a project-scoped actor, got %+v", actor)
	}
}

// TestCallbackPlatformLoginCreatesPlatformActorWhenProjectIdentityExists
// is the mirror case: a platform login must never reuse an identity that
// belongs to a project.
func TestCallbackPlatformLoginCreatesPlatformActorWhenProjectIdentityExists(t *testing.T) {
	f := newFixture(t)
	inProject := f.Actor(providerEmail, testseed.InProject(f.project.ID))
	f.identity(inProject)
	f.state(nil)

	actor := f.signsIn(nil)
	if actor.ID == inProject.ID || actor.ProjectID != nil {
		t.Fatalf("platform login must create a platform-scoped actor, got %+v", actor)
	}
}
