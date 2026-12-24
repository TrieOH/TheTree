package oauth_providers

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
)

// ── CRUD ────────────────────────────────────────────────────────────────

func (f *fixture) create(ctx context.Context, projectID uuid.UUID) (*models.ProjectOAuthProviders, error) {
	return f.ops.CreateProjectOAuthProvider(ctx, models.CreateOAuthProviderInput{
		ProjectID: projectID, Provider: models.GoogleIdentityProvider,
		ClientID: "client-id", ClientSecret: "super-secret",
	})
}

// secret checks that a provider's stored secret is want, sealed.
func (f *fixture) secret(id uuid.UUID, want string) *models.ProjectOAuthProviders {
	f.t.Helper()
	stored, err := f.DB.GetProjectOAuthProvider(context.Background(), id)
	if err != nil {
		f.t.Fatalf("read provider: %v", err)
	}
	if stored.EncryptedClientSecret == want {
		f.t.Fatal("secret must not be stored in plaintext")
	}
	decrypted, err := testseed.Vault.DecryptPrivateKey(stored.EncryptedClientSecret)
	if err != nil {
		f.t.Fatalf("decrypt stored secret: %v", err)
	}
	if string(decrypted) != want {
		f.t.Fatalf("round-trip mismatch: %q", decrypted)
	}
	return stored
}

func TestCreateEncryptsSecret(t *testing.T) {
	f := newFixture(t)

	out, err := f.create(f.as(models.ProjectRoleAdmin), f.project.ID)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if out.ClientID != "client-id" || out.Provider != models.GoogleIdentityProvider {
		t.Fatalf("unexpected output: %+v", out)
	}
	if !f.secret(out.ID, "super-secret").Enabled {
		t.Fatal("created provider must default to enabled")
	}
}

func TestCreateRequiresAdmin(t *testing.T) {
	f := newFixture(t)

	_, err := f.create(f.as(models.ProjectRoleMember), f.project.ID)
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("want forbidden for member, got %v", err)
	}
	if f.count("project_oauth_providers") != 0 {
		t.Fatal("a refused creation left a provider")
	}
}

func TestCreateInAnotherProjectIsForbidden(t *testing.T) {
	f := newFixture(t)

	_, err := f.create(f.as(models.ProjectRoleOwner), f.AProject("other").ID)
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("want forbidden for non-member, got %v", err)
	}
}

func TestListByProject(t *testing.T) {
	f := newFixture(t)
	f.provider(true)

	out, err := f.ops.ListProjectOAuthProviders(f.as(models.ProjectRoleMember), f.project.ID)
	if err != nil {
		t.Fatalf("ListByProject: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("list = %d, want 1", len(out))
	}
	if out[0].ClientID != "proj-client-id" || !out[0].Enabled {
		t.Fatalf("unexpected output: %+v", out[0])
	}
}

func TestUpdateClientSecretEncrypts(t *testing.T) {
	f := newFixture(t)
	id := f.provider(true).ID

	out, err := f.ops.UpdateOAuthProvider(f.as(models.ProjectRoleAdmin), models.UpdateOAuthProviderInput{
		OAuthProviderID: id, ClientSecret: new("new-secret"),
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if out.ClientID != "proj-client-id" {
		t.Fatalf("client id must be untouched, got %q", out.ClientID)
	}
	f.secret(id, "new-secret")
}

func TestUpdateRequiresAdmin(t *testing.T) {
	f := newFixture(t)
	id := f.provider(true).ID

	_, err := f.ops.UpdateOAuthProvider(f.as(models.ProjectRoleMember), models.UpdateOAuthProviderInput{OAuthProviderID: id, ClientID: new("x")})
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("want forbidden for member, got %v", err)
	}
}

func TestEnableAndDisable(t *testing.T) {
	f := newFixture(t)
	id, ctx := f.provider(true).ID, f.as(models.ProjectRoleAdmin)

	disabled, err := f.ops.DisableOAuthProvider(ctx, id)
	if err != nil {
		t.Fatalf("DisableOAuthProvider: %v", err)
	}
	if disabled.Enabled {
		t.Fatal("want disabled")
	}
	enabled, err := f.ops.EnableOAuthProvider(ctx, id)
	if err != nil {
		t.Fatalf("EnableOAuthProvider: %v", err)
	}
	if !enabled.Enabled {
		t.Fatal("want enabled")
	}
}

func TestDeleteHardDeletes(t *testing.T) {
	f := newFixture(t)
	id := f.provider(true).ID

	err := f.ops.DeleteOAuthProvider(f.as(models.ProjectRoleAdmin), id)
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if f.count("project_oauth_providers") != 0 {
		t.Fatal("the provider is still there")
	}
}

func TestDeleteRequiresAdmin(t *testing.T) {
	f := newFixture(t)
	id := f.provider(true).ID

	err := f.ops.DeleteOAuthProvider(f.as(models.ProjectRoleMember), id)
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("want forbidden for member, got %v", err)
	}
	if f.count("project_oauth_providers") != 1 {
		t.Fatal("a refused deletion deleted the provider")
	}
}

// ── Discovery ────────────────────────────────────────────────────────────

// assertDiscovers checks that a scope offers google and nothing else.
func (f *fixture) assertDiscovers(projectID *uuid.UUID) {
	f.t.Helper()
	out, err := f.ops.GetOAuthProviders(context.Background(), projectID)
	if err != nil {
		f.t.Fatalf("GetOAuthProviders: %v", err)
	}
	if len(out) != 1 || out[0].Provider != models.GoogleIdentityProvider {
		f.t.Fatalf("want [google], got %v", out)
	}
}

func TestDiscoveryOfAProjectHidesDisabledProviders(t *testing.T) {
	f := newFixture(t)
	f.provider(true)
	github, err := f.DB.CreateProjectOAuthProvider(context.Background(), sqlc.CreateProjectOAuthProviderParams{
		ProjectID: f.project.ID, Provider: models.GithubIdentityProvider, ClientID: "id", EncryptedClientSecret: "sealed",
	})
	if err != nil {
		t.Fatalf("seed github: %v", err)
	}
	f.Exec(`UPDATE project_oauth_providers SET enabled = false WHERE id = $1`, github.ID)

	f.assertDiscovers(&f.project.ID)
}

func TestDiscoveryOfAnUnknownProject(t *testing.T) {
	_, err := newFixture(t).ops.GetOAuthProviders(context.Background(), new(uuid.New()))
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("want not found, got %v", err)
	}
}

// Only what the environment configures.
func TestDiscoveryOfThePlatform(t *testing.T) {
	newFixture(t).assertDiscovers(nil)
}

// ── Login resolution ─────────────────────────────────────────────────────

func TestResolveLoginProviderPlatformUsesEnvCredentials(t *testing.T) {
	f := newFixture(t)

	out, err := f.ops.resolveLoginProvider(context.Background(), "google", nil)
	if err != nil {
		t.Fatalf("resolveLoginProvider: %v", err)
	}
	if out.Creds.ClientID != "platform-id" || out.Creds.ClientSecret != "platform-secret" {
		t.Fatalf("unexpected credentials: %+v", out.Creds)
	}
	if out.Disabled {
		t.Fatal("platform credentials are never disabled")
	}
	if out.Provider != models.GoogleIdentityProvider {
		t.Fatalf("provider = %v, want google", out.Provider)
	}
}

func TestResolveLoginProviderPlatformNotConfigured(t *testing.T) {
	f := newFixture(t)
	f.ops.PlatformCreds = nil

	_, err := f.ops.resolveLoginProvider(context.Background(), "google", nil)
	if !errors.As(err, new(*errs.ProviderNotConfiguredError)) {
		t.Fatalf("want bad request for missing env credentials, got %v", err)
	}
}

func TestResolveLoginProviderProjectRow(t *testing.T) {
	f := newFixture(t)
	id := f.provider(true).ID
	for _, enabled := range []bool{true, false} {
		f.Exec(`UPDATE project_oauth_providers SET enabled = $2 WHERE id = $1`, id, enabled)

		out, err := f.ops.resolveLoginProvider(context.Background(), "google", &f.project.ID)
		if err != nil {
			t.Fatalf("resolveLoginProvider: %v", err)
		}
		if out.Creds.ClientID != "proj-client-id" || out.Creds.ClientSecret != "proj-secret" {
			t.Fatalf("unexpected credentials: %+v", out.Creds)
		}
		if out.Creds.RedirectURL != "https://app.example.com/callback" {
			t.Fatalf("redirect = %q, want the project callback_url", out.Creds.RedirectURL)
		}
		if out.Disabled == enabled {
			t.Fatalf("a row with enabled=%v resolved as disabled=%v", enabled, out.Disabled)
		}
	}
}

func TestResolveLoginProviderMissingRow(t *testing.T) {
	f := newFixture(t)

	_, err := f.ops.resolveLoginProvider(context.Background(), "google", &f.project.ID)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("want not found for missing row, got %v", err)
	}
}
