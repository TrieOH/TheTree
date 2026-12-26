package oauth_providers

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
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

func TestCreateInAnotherProjectIsForbidden(t *testing.T) {
	f := newFixture(t)

	_, err := f.create(f.as(models.ProjectRoleOwner), f.AProject("other").ID)
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("want forbidden for non-member, got %v", err)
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

// ── Login resolution ─────────────────────────────────────────────────────
