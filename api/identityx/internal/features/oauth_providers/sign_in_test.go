package oauth_providers_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/internal/testsetup"
	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
)

func identities(t *testing.T, f *api.API, bearer string) []models.LinkedIdentity {
	t.Helper()
	rec := f.Do(t, http.MethodGet, "/auth/identities", bearer, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list identities: %d %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Items []models.LinkedIdentity `json:"items"`
	}
	api.Must(t, "decode identities", json.Unmarshal(rec.Body.Bytes(), &body))
	if strings.Contains(rec.Body.String(), "token") {
		t.Fatalf("identities must not expose tokens: %s", rec.Body.String())
	}
	return body.Items
}

// invite leaves an invitation to the project's organization waiting for email.
func invite(f *api.API, email string) {
	f.Exec(`INSERT INTO invitations (target_kind, organization_id, email, role, invited_by, token_hash, expires_at)
		SELECT 'organization', id, $1, 'member', owner_id, $1, NOW() + INTERVAL '1 day' FROM organizations`, email)
}

// invitationNotices is how many invitations an account was told of.
func invitationNotices(t *testing.T, f *api.API, id uuid.UUID) int {
	t.Helper()
	return testsetup.Read[int](f.World, `SELECT count(*) FROM notifications WHERE actor_id = $1 AND kind = 'org_invitation'`, id)
}

func scopes(f *api.API) []struct {
	name string
	id   *uuid.UUID
} {
	return []struct {
		name string
		id   *uuid.UUID
	}{{"platform", nil}, {"project", &f.App.ID}}
}

// A verified password account gets the provider linked on its first OAuth
// sign-in with the same email: no second account, the password still works
// and has_password stays true on every response.
func TestOAuthAutoLinksVerifiedPasswordAccount(t *testing.T) {
	f := api.New(t)
	for _, sc := range scopes(f) {
		t.Run(sc.name, func(t *testing.T) {
			email := "verified-" + sc.name + "@example.com"
			invite(f, email)
			f.Register(t, email, "S3curePassw0rd!", sc.id)
			actor := f.ActorByEmail(t, email, sc.id)
			api.Must(t, "verify", f.DB.UpdateActorVerifiedAt(context.Background(), db.UpdateActorVerifiedAtParams{ActorID: actor.ID, VerifiedAt: new(time.Now())}))

			login := api.DecodeTokens(t, f.Login(t, email, "S3curePassw0rd!", sc.id), http.StatusOK)
			if !login.HasPassword {
				t.Fatal("login must report has_password true")
			}

			f.Provider.As("google-verified-"+sc.name, strings.ToUpper(email[:1])+email[1:])
			cb := api.DecodeTokens(t, f.OauthSignIn(t, sc.id), http.StatusCreated)
			if !cb.HasPassword {
				t.Fatal("callback into a verified password account must report has_password true")
			}
			ident := f.Introspect(t, cb.AccessToken)
			if ident.Sub.ID != actor.ID || !ident.HasPassword {
				t.Fatalf("callback must sign in to the existing account with a password, got %+v", ident)
			}
			if n := f.CountHumans(t, email, sc.id); n != 1 {
				t.Fatalf("want one account per email, got %d", n)
			}
			ids := identities(t, f, cb.AccessToken)
			if len(ids) != 1 || ids[0].Provider != models.GoogleIdentityProvider {
				t.Fatalf("want google linked, got %+v", ids)
			}
			// Signing in again with the provider finds the linked identity.
			again := api.DecodeTokens(t, f.OauthSignIn(t, sc.id), http.StatusCreated)
			if f.Introspect(t, again.AccessToken).Sub.ID != actor.ID {
				t.Fatal("second OAuth sign-in must reach the same account")
			}
			api.DecodeTokens(t, f.Login(t, email, "S3curePassw0rd!", sc.id), http.StatusOK)
			if invitationNotices(t, f, actor.ID) != 0 {
				t.Fatal("a verified account hears of its invitations when it is verified, not here")
			}
		})
	}
}

// An unverified password pre-registration loses its password when the
// email's owner signs in with OAuth: the account is verified, the
// pre-registered password and every earlier session stop working, and the
// owner is held by the password-setup gate until setting a fresh password.
func TestOAuthAutoLinkClearsUnverifiedPassword(t *testing.T) {
	f := api.New(t)
	for _, sc := range scopes(f) {
		t.Run(sc.name, func(t *testing.T) {
			email := "squatted-" + sc.name + "@example.com"
			invite(f, email)
			f.Register(t, email, "Squatter123!", sc.id)
			squatter := api.DecodeTokens(t, f.Login(t, email, "Squatter123!", sc.id), http.StatusOK)
			actor := f.ActorByEmail(t, email, sc.id)

			f.Provider.As("google-owner-"+sc.name, email)
			cb := api.DecodeTokens(t, f.OauthSignIn(t, sc.id), http.StatusCreated)
			if cb.HasPassword {
				t.Fatal("callback must report has_password false after clearing the password")
			}

			after := f.ActorByEmail(t, email, sc.id)
			if after.ID != actor.ID || after.PasswordHash != nil || after.VerifiedAt == nil {
				t.Fatalf("want same account, no password, verified; got %+v", after)
			}
			api.WantProblem(t, f.Login(t, email, "Squatter123!", sc.id), http.StatusUnauthorized, "invalid-credentials")
			api.WantProblem(t, f.Do(t, http.MethodGet, "/auth/introspect", squatter.AccessToken, ""), http.StatusUnauthorized, "token-revoked")
			api.WantProblem(t, f.Do(t, http.MethodPost, "/auth/refresh", "", "", "Refresh-Token", squatter.RefreshToken), http.StatusUnauthorized, "token-revoked")

			wantNotices := 0 // a project's own users aren't invited to anything
			if sc.id == nil {
				wantNotices = 1
			}
			if got := invitationNotices(t, f, actor.ID); got != wantNotices {
				t.Fatalf("told of %d invitations, want %d", got, wantNotices)
			}

			// The gate holds the owner until a password is set.
			api.WantProblem(t, f.Do(t, http.MethodGet, "/auth/identities", cb.AccessToken, ""), http.StatusForbidden, "password-setup-required")
			if f.Introspect(t, cb.AccessToken).HasPassword {
				t.Fatal("introspect must report has_password false")
			}
			set := api.DecodeTokens(t, f.Do(t, http.MethodPost, "/auth/set-password", cb.AccessToken, `{"password":"Owner-Passw0rd!"}`), http.StatusOK)
			if !set.HasPassword {
				t.Fatal("set-password must answer has_password true")
			}
			api.WantProblem(t, f.Do(t, http.MethodGet, "/auth/introspect", cb.AccessToken, ""), http.StatusUnauthorized, "token-revoked")
			if len(identities(t, f, set.AccessToken)) != 1 {
				t.Fatal("the new token must pass the gate and list google")
			}
			api.WantProblem(t, f.Do(t, http.MethodPost, "/auth/set-password", set.AccessToken, `{"password":"Another-Passw0rd!"}`), http.StatusConflict, "password-already-set")
			api.DecodeTokens(t, f.Login(t, email, "Owner-Passw0rd!", sc.id), http.StatusOK)
		})
	}
}

// A first-time provider account with no account for its email signs up as
// before: no password, verified, held by the gate; a later sign-in reaches
// the same account.
func TestOAuthSignUpThenSignIn(t *testing.T) {
	f := api.New(t)
	for _, sc := range scopes(f) {
		t.Run(sc.name, func(t *testing.T) {
			email := "fresh-" + sc.name + "@example.com"
			f.Provider.As("google-fresh-"+sc.name, email)
			first := api.DecodeTokens(t, f.OauthSignIn(t, sc.id), http.StatusCreated)
			if first.HasPassword {
				t.Fatal("an OAuth sign-up has no password")
			}
			second := api.DecodeTokens(t, f.OauthSignIn(t, sc.id), http.StatusCreated)
			a, b := f.Introspect(t, first.AccessToken), f.Introspect(t, second.AccessToken)
			if a.Sub.ID != b.Sub.ID || a.HasPassword {
				t.Fatalf("want the same account without a password, got %+v / %+v", a, b)
			}
			actor := f.ActorByEmail(t, email, sc.id)
			if actor.VerifiedAt == nil || actor.AuthMethod != models.GoogleAuthMethod {
				t.Fatalf("want verified google account, got %+v", actor)
			}
			// Password registration for the same email is now taken.
			rec := f.Do(t, http.MethodPost, "/auth/register"+api.ScopeQuery(sc.id), "", `{"email":"`+email+`","password":"S3curePassw0rd!"}`)
			api.WantProblem(t, rec, http.StatusConflict, "email-taken-for-scope")
		})
	}
}

// A provider that does not vouch for the email links nothing: the existing
// account keeps its password and the sign-in is refused.
func TestOAuthUnverifiedProviderEmailDoesNotLink(t *testing.T) {
	f := api.New(t)
	email := "unvouched@example.com"
	f.Register(t, email, "S3curePassw0rd!", nil)
	f.Provider.AsUnverified("google-unvouched", email)
	api.WantProblem(t, f.OauthSignIn(t, nil), http.StatusUnauthorized, "oauth-email-unverified")
	if f.ActorByEmail(t, email, nil).PasswordHash == nil {
		t.Fatal("the password must survive")
	}
}

// Auto-linking keeps PR 7's deactivation rules: within the grace window the
// account comes back, past it the sign-in is refused.
func TestOAuthAutoLinkDeactivatedAccount(t *testing.T) {
	f := api.New(t)
	ctx := context.Background()

	email := "paused@example.com"
	f.Register(t, email, "S3curePassw0rd!", nil)
	actor := f.ActorByEmail(t, email, nil)
	api.Must(t, "verify", f.DB.UpdateActorVerifiedAt(ctx, db.UpdateActorVerifiedAtParams{ActorID: actor.ID, VerifiedAt: new(time.Now())}))
	api.Must(t, "deactivate", f.DB.DeactivateActor(ctx, actor.ID))
	f.Provider.As("google-paused", email)
	api.DecodeTokens(t, f.OauthSignIn(t, nil), http.StatusCreated)
	if f.ActorByEmail(t, email, nil).DeactivatedAt != nil {
		t.Fatal("an OAuth sign-in within the grace window must reactivate the account")
	}

	gone := "gone@example.com"
	f.Register(t, gone, "S3curePassw0rd!", nil)
	goneActor := f.ActorByEmail(t, gone, nil)
	_, err := f.Pool.Exec(ctx, `UPDATE actors SET verified_at = NOW(), deactivated_at = NOW() - INTERVAL '31 days' WHERE id = $1`, goneActor.ID)
	api.Must(t, "age deactivation", err)
	f.Provider.As("google-gone", gone)
	api.WantProblem(t, f.OauthSignIn(t, nil), http.StatusUnauthorized, "invalid-credentials")
	ids, err := f.DB.ListExternalIdentitiesByActor(ctx, goneActor.ID)
	api.Must(t, "list", err)
	if len(ids) != 0 {
		t.Fatal("nothing may be linked to an account past its grace window")
	}
}

// The gate refuses a password-less human everywhere but the allowlist.
func TestPasswordSetupGateAllowlist(t *testing.T) {
	f := api.New(t)
	f.Provider.As("google-gated", "gated@example.com")
	pair := api.DecodeTokens(t, f.OauthSignIn(t, nil), http.StatusCreated)

	api.WantProblem(t, f.Do(t, http.MethodGet, "/me/notifications", pair.AccessToken, ""), http.StatusForbidden, "password-setup-required")
	api.WantProblem(t, f.Do(t, http.MethodGet, "/auth/identities", pair.AccessToken, ""), http.StatusForbidden, "password-setup-required")
	api.WantProblem(t, f.Do(t, http.MethodPost, "/auth/change-password", pair.AccessToken, `{"current_password":"x","new_password":"S3curePassw0rd!"}`), http.StatusForbidden, "password-setup-required")

	if f.Introspect(t, pair.AccessToken).HasPassword {
		t.Fatal("introspect is allowlisted and reports has_password false")
	}
	refreshed := api.DecodeTokens(t, f.Do(t, http.MethodPost, "/auth/refresh", "", "", "Refresh-Token", pair.RefreshToken), http.StatusOK)
	if refreshed.HasPassword {
		t.Fatal("refresh is allowlisted and still reports has_password false")
	}
	if rec := f.Do(t, http.MethodPost, "/auth/logout", refreshed.AccessToken, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("logout is allowlisted, got %d %s", rec.Code, rec.Body.String())
	}
	other := api.DecodeTokens(t, f.OauthSignIn(t, nil), http.StatusCreated)
	if rec := f.Do(t, http.MethodPost, "/auth/logout-all", other.AccessToken, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("logout-all is allowlisted, got %d %s", rec.Code, rec.Body.String())
	}

	// A password set elsewhere frees a still-flagged token at once.
	time.Sleep(time.Second) // past logout-all's session cutoff second
	fresh := api.DecodeTokens(t, f.OauthSignIn(t, nil), http.StatusCreated)
	stale := api.DecodeTokens(t, f.OauthSignIn(t, nil), http.StatusCreated)
	api.DecodeTokens(t, f.Do(t, http.MethodPost, "/auth/set-password", fresh.AccessToken, `{"password":"S3curePassw0rd!"}`), http.StatusOK)
	if rec := f.Do(t, http.MethodGet, "/me/export", stale.AccessToken, ""); rec.Code != http.StatusOK {
		t.Fatalf("a flagged token must pass once the password exists, got %d %s", rec.Code, rec.Body.String())
	}
	if !f.Introspect(t, stale.AccessToken).HasPassword {
		t.Fatal("introspect must re-read a flagged token's actor")
	}
}

// Explicit linking: list, link, idempotent relink, the CSRF and ownership
// guards, and unlinking with its last-sign-in-method guard.
func TestExplicitIdentityLinking(t *testing.T) {
	f := api.New(t)
	ctx := context.Background()

	email := "linker@example.com"
	f.Register(t, email, "S3curePassw0rd!", nil)
	alice := api.DecodeTokens(t, f.Login(t, email, "S3curePassw0rd!", nil), http.StatusOK)
	f.Register(t, "bob@example.com", "S3curePassw0rd!", nil)
	bob := api.DecodeTokens(t, f.Login(t, "bob@example.com", "S3curePassw0rd!", nil), http.StatusOK)
	if len(identities(t, f, alice.AccessToken)) != 0 {
		t.Fatal("a password account starts with no linked provider")
	}

	// Link a provider account with an unrelated email.
	f.Provider.As("google-alice", "alice.personal@gmail.com")
	state := f.LinkState(t, alice.AccessToken)
	if rec := f.LinkCallback(t, "google", alice.AccessToken, state); rec.Code != http.StatusCreated {
		t.Fatalf("link: %d %s", rec.Code, rec.Body.String())
	}
	ids := identities(t, f, alice.AccessToken)
	if len(ids) != 1 || ids[0].Provider != models.GoogleIdentityProvider || ids[0].CreatedAt.IsZero() {
		t.Fatalf("want google linked, got %+v", ids)
	}
	// Signing in with it now reaches alice.
	signIn := api.DecodeTokens(t, f.OauthSignIn(t, nil), http.StatusCreated)
	aliceID := f.Introspect(t, alice.AccessToken).Sub.ID
	if f.Introspect(t, signIn.AccessToken).Sub.ID != aliceID {
		t.Fatal("the linked provider must sign in to alice")
	}
	// Relinking the same provider account is a no-op.
	if rec := f.LinkCallback(t, "google", alice.AccessToken, f.LinkState(t, alice.AccessToken)); rec.Code != http.StatusCreated {
		t.Fatalf("relink: %d %s", rec.Code, rec.Body.String())
	}

	// A state alice started cannot be redeemed by bob (forged redirect).
	stolen := f.LinkState(t, alice.AccessToken)
	api.WantProblem(t, f.LinkCallback(t, "google", bob.AccessToken, stolen), http.StatusBadRequest, "oauth-state-mismatch")
	// A sign-in state is not a link state, and a link state signs no one in.
	api.WantProblem(t, f.LinkCallback(t, "google", bob.AccessToken, f.SignInState(t, "google", nil)), http.StatusBadRequest, "oauth-state-mismatch")
	linkOnly := f.LinkState(t, bob.AccessToken)
	api.WantProblem(t, f.Do(t, http.MethodGet, "/auth/google/callback?code=c&state="+linkOnly, "", ""), http.StatusBadRequest, "oauth-state-mismatch")
	// A link state is bound to its provider too.
	api.WantProblem(t, f.LinkCallback(t, "github", bob.AccessToken, f.LinkState(t, bob.AccessToken)), http.StatusBadRequest, "oauth-state-mismatch")

	// Alice's google account cannot be linked to bob.
	api.WantProblem(t, f.LinkCallback(t, "google", bob.AccessToken, f.LinkState(t, bob.AccessToken)), http.StatusConflict, "identity-linked-to-another-account")
	// A second google account for alice is refused.
	f.Provider.As("google-alice-2", "alice.work@gmail.com")
	api.WantProblem(t, f.LinkCallback(t, "google", alice.AccessToken, f.LinkState(t, alice.AccessToken)), http.StatusConflict, "provider-already-linked")

	// Alice has a password, so she may unlink her only provider.
	if rec := f.Do(t, http.MethodDelete, "/auth/identities/google", alice.AccessToken, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("unlink: %d %s", rec.Code, rec.Body.String())
	}
	api.WantProblem(t, f.Do(t, http.MethodDelete, "/auth/identities/google", alice.AccessToken, ""), http.StatusNotFound, "not-found")

	// A password-less account keeps its last provider.
	f.Provider.As("google-carol", "carol@example.com")
	carol := api.DecodeTokens(t, f.OauthSignIn(t, nil), http.StatusCreated)
	carolID := f.Introspect(t, carol.AccessToken).Sub.ID
	carolCtx := models.WithIdentity(ctx, &models.Identity{
		Sub:  models.Subject{ID: carolID, Type: models.HumanActorType},
		Cred: models.Credential{Type: models.TokenCredentialType},
	})
	_, err := f.DB.CreateExternalIdentity(ctx, db.CreateExternalIdentityParams{
		ActorID:  carolID,
		Provider: models.GithubIdentityProvider,
		Subject:  "github-carol",
	})
	api.Must(t, "seed github", err)
	api.Must(t, "unlink one of two", f.OAuthProviders.UnlinkIdentity(carolCtx, testsetup.Caller(carolCtx), "github"))
	err = f.OAuthProviders.UnlinkIdentity(carolCtx, testsetup.Caller(carolCtx), "google")
	if !errors.Is(err, errs.ErrLastSignInMethod) {
		t.Fatalf("want last-sign-in-method, got %v", err)
	}
	// The HTTP route answers the gate first for such an account.
	api.WantProblem(t, f.Do(t, http.MethodDelete, "/auth/identities/google", carol.AccessToken, ""), http.StatusForbidden, "password-setup-required")
}
