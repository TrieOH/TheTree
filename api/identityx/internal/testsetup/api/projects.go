package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"IdentityX/gen/db"
	"IdentityX/internal/testsetup"
	"IdentityX/models"
)

// PublishAgreement publishes a major of the agreement that takes effect at
// the given time.
func (f *API) PublishAgreement(t *testing.T, major int, at time.Time) *models.LegalDocument {
	t.Helper()
	doc, err := f.DB.InsertLegalDocument(context.Background(), db.InsertLegalDocumentParams{
		Kind:        models.LegalProjectAgreement,
		Major:       major,
		Change:      models.LegalMajor,
		Summary:     "Changed.",
		Content:     "Text",
		ContentHash: "hash",
		EffectiveAt: at,
	})
	Must(t, "publish agreement", err)
	return doc
}

// SignUp makes a platform account and returns it with a session.
func (f *API) SignUp(t *testing.T, email string) (*models.Actor, string) {
	t.Helper()
	f.Register(t, email, Password, nil)
	return f.ActorByEmail(t, email, nil), DecodeTokens(t, f.Login(t, email, Password, nil), http.StatusOK).AccessToken
}

func (f *API) CreateProject(t *testing.T, token, slug, more string) *httptest.ResponseRecorder {
	t.Helper()
	return f.Do(t, http.MethodPost, "/projects", token, `{"name":"Acme","brand_slug":"`+slug+`"`+more+`}`)
}

func DecodeAs[T any](t *testing.T, rec *httptest.ResponseRecorder, status int) T {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("want %d, got %d: %s", status, rec.Code, rec.Body.String())
	}
	var out T
	Must(t, "decode", json.Unmarshal(rec.Body.Bytes(), &out))
	return out
}

func (f *API) Scalar(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var out string
	Must(t, sql, f.Pool.QueryRow(t.Context(), sql, args...).Scan(&out))
	return out
}

// GiveProject makes the actor the owner of the fixture's project, which has
// users and a social login.
func (f *API) GiveProject(t *testing.T, owner *models.Actor) {
	t.Helper()
	f.Exec(`UPDATE projects SET organization_id = NULL, owner_id = $1 WHERE id = $2`, owner.ID, f.App.ID)
	f.Exec(`INSERT INTO project_members (project_id, actor_id, role) VALUES ($1, $2, 'owner')`, f.App.ID, owner.ID)
}

type OverdueProblem struct {
	Type      string `json:"type"`
	Token     string `json:"data_access_token"`
	ExpiresIn int    `json:"data_access_expires_in"`
}

// seedProject makes an organization, a project and its google provider. It
// writes the rows, so nothing of it is in the audit log or on the queue.
func (f *API) seedProject(t *testing.T) *models.Project {
	t.Helper()
	ctx := context.Background()
	owner, err := f.DB.RegisterActor(ctx, db.RegisterActorParams{
		AuthMethod: models.PasswordAuthMethod, PasswordHash: new("h"), Email: new("owner@trieoh.com"), Type: models.HumanActorType,
	})
	Must(t, "owner", err)
	org, err := f.DB.CreateOrganization(ctx, db.CreateOrganizationParams{
		OwnerID: &owner.ID, Name: "org", Slug: "org", Visibility: models.ProfileVisibilityPublic,
	})
	Must(t, "organization", err)
	Must(t, "organization's owner", f.DB.AddOrganizationMember(ctx, db.AddOrganizationMemberParams{
		OrganizationID: org.ID, ActorID: owner.ID, Role: models.OrganizationRoleOwner,
	}))
	project, err := f.DB.CreateProject(ctx, db.CreateProjectParams{
		OwnerID: &owner.ID, OrganizationID: &org.ID, BrandSlug: "app", Name: "app", Metadata: json.RawMessage(`{}`),
	})
	Must(t, "project", err)
	secret, err := testsetup.Vault.EncryptPrivateKey([]byte("proj-secret"))
	Must(t, "seal", err)
	_, err = f.DB.CreateProjectOAuthProvider(ctx, db.CreateProjectOAuthProviderParams{
		ProjectID:             project.ID,
		Provider:              models.GoogleIdentityProvider,
		ClientID:              "proj-google",
		EncryptedClientSecret: secret,
		CallbackUrl:           "https://app.test/callback",
	})
	Must(t, "provider", err)
	return project
}

const Password = "S3curePassw0rd!"

// RequireLegal turns the enforcement switch on.
func (f *API) RequireLegal() { f.LegalDocuments.Required = true }

func SignUpBody(email, documents string) string {
	return `{"email":"` + email + `","password":"` + Password + `","documents":` + documents + `}`
}

func (f *API) Path(rest string) string {
	return "/projects/" + f.App.ID.String() + rest
}
