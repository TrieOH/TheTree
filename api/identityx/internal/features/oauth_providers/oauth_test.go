package oauth_providers

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
)

// ── Connect ──────────────────────────────────────────────────────────────

// connect starts a google login and gives the query of the consent URL.
func (f *fixture) connect(projectID *uuid.UUID) url.Values {
	f.t.Helper()
	connectURL, err := f.ops.GetOAuthConnect(context.Background(), "google", projectID, new(true))
	if err != nil {
		f.t.Fatalf("Connect: %v", err)
	}
	parsed, err := url.Parse(connectURL)
	if err != nil {
		f.t.Fatalf("parse connect url: %v", err)
	}
	return parsed.Query()
}

func TestConnectPlatformUsesEnvCredentials(t *testing.T) {
	f := newFixture(t)

	query := f.connect(nil)
	if got := query.Get("client_id"); got != "platform-id" {
		t.Fatalf("client_id = %q, want %q", got, "platform-id")
	}
	if query.Get("state") == "" {
		t.Fatal("state param must be present")
	}
	created := f.theState()
	if created.ProjectID != nil {
		t.Fatalf("platform state must not carry a project, got %v", created.ProjectID)
	}
	if created.State != query.Get("state") {
		t.Fatalf("stored state %q != URL state %q", created.State, query.Get("state"))
	}
}

func TestConnectProjectUsesProjectCredentials(t *testing.T) {
	f := newFixture(t)
	row := f.provider(true)

	query := f.connect(&f.project.ID)
	if got := query.Get("client_id"); got != "proj-client-id" {
		t.Fatalf("client_id = %q, want %q", got, "proj-client-id")
	}
	if got := query.Get("redirect_uri"); got != row.CallbackURL {
		t.Fatalf("redirect_uri = %q, want the project callback_url %q", got, row.CallbackURL)
	}
	if created := f.theState(); created.ProjectID == nil || *created.ProjectID != f.project.ID {
		t.Fatalf("state must carry the project, got %+v", created)
	}
}

func TestConnectRecordsTosVersionOnState(t *testing.T) {
	f := newFixture(t)
	f.terms(3)
	f.provider(true)

	for name, accepted := range map[string]*bool{"unsaid": nil, "refused": new(false)} {
		_, err := f.ops.GetOAuthConnect(context.Background(), "google", &f.project.ID, accepted)
		if !errors.Is(err, errs.ErrTermsNotAccepted) {
			t.Fatalf("%s: want terms not accepted, got %v", name, err)
		}
	}
	f.connect(&f.project.ID)
	if got := f.theState().TosVersion; got == nil || *got != 3 {
		t.Fatalf("state must carry the terms version the user agreed to (3), got %v", got)
	}
}

func TestConnectDisabledProviderStillReturnsURL(t *testing.T) {
	f := newFixture(t)
	f.provider(false)
	f.connect(&f.project.ID)
}

func TestConnectProviderNotConfigured(t *testing.T) {
	f := newFixture(t)

	_, err := f.ops.GetOAuthConnect(context.Background(), "google", &f.project.ID, new(true))
	if !errors.As(err, new(*errs.ProviderNotConfiguredError)) {
		t.Fatalf("want bad request, got %v", err)
	}
}

func TestConnectUnknownProject(t *testing.T) {
	f := newFixture(t)

	_, err := f.ops.GetOAuthConnect(context.Background(), "google", new(uuid.New()), new(true))
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("want not found, got %v", err)
	}
}

func TestConnectUnsupportedProvider(t *testing.T) {
	f := newFixture(t)

	_, err := f.ops.GetOAuthConnect(context.Background(), "x", nil, nil)
	if !errors.As(err, new(*errs.UnsupportedProviderError)) {
		t.Fatalf("want bad request, got %v", err)
	}
}

// ── Callback ─────────────────────────────────────────────────────────────

func TestCallbackSignupNewIdentity(t *testing.T) {
	f := newFixture(t)
	f.state(nil)

	actor := f.signsIn(nil)
	if actor.ProjectID != nil {
		t.Fatalf("platform signup must stay platform-scoped, got %v", actor.ProjectID)
	}
	if *actor.Email != providerEmail || actor.VerifiedAt == nil {
		t.Fatalf("want the provider's verified email, got %+v", actor)
	}
	if n := f.count("oauth_login_states"); n != 0 {
		t.Fatalf("%d states left, want the one used up", n)
	}
}

func TestCallbackProjectSignupScopesActorToProject(t *testing.T) {
	f := newFixture(t)
	f.provider(true)
	f.state(&f.project.ID)

	actor := f.signsIn(&f.project.ID)
	if actor.ProjectID == nil || *actor.ProjectID != f.project.ID {
		t.Fatalf("want actor scoped to project %s, got %v", f.project.ID, actor.ProjectID)
	}
}

// assertSignsBackIn checks that a login with a linked account signs in to it
// and keeps the provider's new token.
func (f *fixture) assertSignsBackIn(actor *models.Actor) {
	f.t.Helper()
	f.identity(actor)
	accounts := f.count("actors")
	if got := f.signsIn(actor.ProjectID); got.ID != actor.ID {
		f.t.Fatalf("signed in as %s, want %s", got.ID, actor.ID)
	}
	if n := f.count("actors"); n != accounts {
		f.t.Fatalf("signing back in made %d accounts", n-accounts)
	}
	if token := testseed.Read[string](f.World, `SELECT encrypted_access_token FROM actor_external_identities`); token == "old-token" {
		f.t.Fatal("the provider's new token wasn't kept")
	}
}

func TestCallbackExistingIdentityLogsIn(t *testing.T) {
	f := newFixture(t)
	f.state(nil)
	f.assertSignsBackIn(f.Actor("actor@trieoh.com"))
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
	accounts := f.count("actors")

	_, err := f.callback()
	if !errors.As(err, new(*errs.ProviderDisabledError)) {
		t.Fatalf("want forbidden, got %v", err)
	}
	if n := f.count("actors"); n != accounts {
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

// projectSignup starts a first-time sign-up to the project that saw a
// version of its terms at connect.
func (f *fixture) projectSignup(seenTos *int) {
	f.t.Helper()
	f.provider(true)
	f.state(&f.project.ID, func(s *sqlc.CreateOAuthLoginStateParams) { s.TosVersion = seenTos })
}

func TestCallbackSignupRefusedWhenTosChangedSinceConnect(t *testing.T) {
	for name, tc := range map[string]struct {
		seen *int
		now  int
	}{
		"changed": {new(1), 2},
		"added":   {nil, 1},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.projectSignup(tc.seen)
			f.terms(tc.now)
			accounts := f.count("actors")

			_, err := f.callback()
			if !errors.Is(err, errs.ErrTermsNotAccepted) {
				t.Fatalf("a sign-up whose terms changed since connect must ask for consent again, got %v", err)
			}
			if f.count("tos_acceptances") != 0 || f.count("actors") != accounts {
				t.Fatal("a refused sign-up left something behind")
			}
		})
	}
}

func TestCallbackSignupRecordsTosSeenAtConnect(t *testing.T) {
	f := newFixture(t)
	f.projectSignup(new(2))
	f.terms(2)

	f.signsIn(&f.project.ID)
	if got := testseed.Read[int](f.World, `SELECT tos_version FROM tos_acceptances`); got != 2 {
		t.Fatalf("want the acceptance of version 2, got %d", got)
	}
}
