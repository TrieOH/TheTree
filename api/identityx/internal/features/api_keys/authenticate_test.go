package api_keys

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/authz"
	"IdentityX/models"
	"IdentityX/ports"
	"lib/apikeys"

	"github.com/TrieOH/ts/kit/database"

	"github.com/ovechkin-dm/mockio/v2/mock"
)

// authTestOps bundles the per-test mocks backing Authenticate. The HMAC
// secret is shared with the generated key, so verification is real crypto,
// not another mock.
type authTestOps struct {
	apiKeys  ports.APIKeysRepo
	actors   ports.ActorRepo
	projects ports.ProjectRepo
	orgs     ports.OrganizationRepo
	ops      *Operations
}

func newAuthTestOps(t *testing.T, secret []byte) *authTestOps {
	t.Helper()
	ctrl := mock.NewMockController(t)
	o := &authTestOps{
		apiKeys:  mock.Mock[ports.APIKeysRepo](ctrl),
		actors:   mock.Mock[ports.ActorRepo](ctrl),
		projects: mock.Mock[ports.ProjectRepo](ctrl),
		orgs:     mock.Mock[ports.OrganizationRepo](ctrl),
	}
	o.ops = New(Deps{
		HmacSecret: secret,
		Actors:     o.actors,
		APIKeys:    o.apiKeys,
		Projects:   o.projects,
		Authz:      authz.New(o.orgs, o.projects, mock.Mock[ports.PlatformRolesRepo](ctrl)),
	})
	return o
}

// mintedKey generates a real key with the given secret and returns the raw
// string plus the stored row shape Authenticate looks up by prefix.
func mintedKey(t *testing.T, secret []byte, expiresAt *time.Time) (string, models.APIKey, models.Actor) {
	t.Helper()
	generated, err := apikeys.GenerateAPIKey("acme", "prod", secret)
	if err != nil {
		t.Fatalf("GenerateAPIKey: %v", err)
	}
	projectID := uuid.New()
	email := "svc@acme.example"
	actor := models.Actor{
		ID: projectID, ProjectID: &projectID, Email: &email,
		Type: models.MachineActorType,
	}
	apiKey := models.APIKey{
		ID: uuid.New(), SubjectID: actor.ID, DisplayPrefix: generated.DisplayPrefix,
		KeyHash: generated.Hash, ExpiresAt: expiresAt,
	}
	return generated.Raw, apiKey, actor
}

func TestAuthenticateValidKeyShapesIdentity(t *testing.T) {
	secret := []byte("test-hmac-secret")
	raw, apiKey, actor := mintedKey(t, secret, nil)
	o := newAuthTestOps(t, secret)
	mock.When(o.apiKeys.GetWithActorByPrefix(mock.AnyContext(), mock.Equal(apiKey.DisplayPrefix))).ThenReturn(&apiKey, &actor, nil)

	ident, err := o.ops.Authenticate(context.Background(), raw)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	if ident.Sub.ID != actor.ID {
		t.Fatalf("sub.id = %s, want %s", ident.Sub.ID, actor.ID)
	}
	if ident.Sub.ProjectID == nil || *ident.Sub.ProjectID != *actor.ProjectID {
		t.Fatalf("sub.project_id = %v, want %v", ident.Sub.ProjectID, actor.ProjectID)
	}
	if ident.Cred.Type != models.APIKeyCredentialType {
		t.Fatalf("cred type = %q, want %q", ident.Cred.Type, models.APIKeyCredentialType)
	}
	if ident.Cred.ID == nil || *ident.Cred.ID != apiKey.ID {
		t.Fatalf("cred id = %v, want %v", ident.Cred.ID, apiKey.ID)
	}
	if ident.Cred.Raw != raw {
		t.Fatalf("cred raw = %q, want the presented key", ident.Cred.Raw)
	}
}

func TestAuthenticateHmacMismatchRejected(t *testing.T) {
	secret := []byte("test-hmac-secret")
	raw, _, actor := mintedKey(t, secret, nil)
	o := newAuthTestOps(t, secret)
	parsed, err := apikeys.ParseAPIKey(raw)
	if err != nil {
		t.Fatalf("ParseAPIKey: %v", err)
	}
	// The stored row is keyed by the raw key's own prefix, but its hash was
	// computed with a different secret, so verification must fail.
	other, err := apikeys.GenerateAPIKey("acme", "prod", []byte("other-secret"))
	if err != nil {
		t.Fatalf("GenerateAPIKey: %v", err)
	}
	mock.When(o.apiKeys.GetWithActorByPrefix(mock.AnyContext(), mock.Equal(parsed.DisplayPrefix))).
		ThenReturn(&models.APIKey{ID: uuid.New(), SubjectID: actor.ID, DisplayPrefix: parsed.DisplayPrefix, KeyHash: other.Hash}, &actor, nil)

	_, err = o.ops.Authenticate(context.Background(), raw)
	if !errors.Is(err, errs.ErrInvalidAPIKey) {
		t.Fatalf("want forbidden, got %v", err)
	}
}

func TestAuthenticateExpiredKeyRejected(t *testing.T) {
	secret := []byte("test-hmac-secret")
	expiresAt := time.Now().Add(-time.Minute)
	raw, apiKey, actor := mintedKey(t, secret, &expiresAt)
	o := newAuthTestOps(t, secret)
	mock.When(o.apiKeys.GetWithActorByPrefix(mock.AnyContext(), mock.Equal(apiKey.DisplayPrefix))).ThenReturn(&apiKey, &actor, nil)

	_, err := o.ops.Authenticate(context.Background(), raw)
	if !errors.Is(err, errs.ErrAPIKeyExpired) {
		t.Fatalf("want forbidden, got %v", err)
	}
}

func TestAuthenticateUnknownPrefixRejected(t *testing.T) {
	secret := []byte("test-hmac-secret")
	o := newAuthTestOps(t, secret)
	mock.When(o.apiKeys.GetWithActorByPrefix(mock.AnyContext(), mock.Any[string]())).
		ThenReturn(nil, nil, database.ErrNotFound)

	_, err := o.ops.Authenticate(context.Background(), "idk-anything")
	if !errors.Is(err, errs.ErrInvalidAPIKey) {
		t.Fatalf("want forbidden, got %v", err)
	}
}

func TestAuthenticateInvalidRawKeyRejected(t *testing.T) {
	o := newAuthTestOps(t, []byte("test-hmac-secret"))

	_, err := o.ops.Authenticate(context.Background(), "not-a-key")
	if !errors.Is(err, errs.ErrInvalidAPIKey) {
		t.Fatalf("want forbidden, got %v", err)
	}
}

func TestAuthenticateMissingJoinedActorRejected(t *testing.T) {
	secret := []byte("test-hmac-secret")
	raw, apiKey, _ := mintedKey(t, secret, nil)
	o := newAuthTestOps(t, secret)
	// With an INNER JOIN, an API key whose actor is missing yields ErrNotFound.
	mock.When(o.apiKeys.GetWithActorByPrefix(mock.AnyContext(), mock.Equal(apiKey.DisplayPrefix))).
		ThenReturn(nil, nil, database.ErrNotFound)

	_, err := o.ops.Authenticate(context.Background(), raw)
	if !errors.Is(err, errs.ErrInvalidAPIKey) {
		t.Fatalf("want forbidden, got %v", err)
	}
}

func TestAuthenticateLookupDBErrorPropagates(t *testing.T) {
	secret := []byte("test-hmac-secret")
	raw, apiKey, _ := mintedKey(t, secret, nil)
	o := newAuthTestOps(t, secret)
	dbErr := errors.New("column project_id does not exist")
	mock.When(o.apiKeys.GetWithActorByPrefix(mock.AnyContext(), mock.Equal(apiKey.DisplayPrefix))).
		ThenReturn(nil, nil, dbErr)

	_, err := o.ops.Authenticate(context.Background(), raw)
	if !errors.Is(err, dbErr) {
		t.Fatalf("want db error %v, got %v", dbErr, err)
	}
	if errors.Is(err, errs.ErrInvalidAPIKey) {
		t.Fatalf("db error must not be masked as ErrInvalidAPIKey")
	}
}

func TestKeyProject(t *testing.T) {
	secret := []byte("test-hmac-secret")
	past := time.Now().Add(-time.Hour)
	other := uuid.New()
	cases := []struct {
		name    string
		expires *time.Time
		change  func(k *models.APIKey, a *models.Actor)
		want    func(a uuid.UUID) string
	}{
		{"the key's project", nil, func(k *models.APIKey, _ *models.Actor) { k.ProjectID = &other }, func(uuid.UUID) string { return other.String() }},
		{"an old key: its actor's project", nil, func(*models.APIKey, *models.Actor) {}, uuid.UUID.String},
		{"a platform key", nil, func(_ *models.APIKey, a *models.Actor) { a.ProjectID = nil }, func(uuid.UUID) string { return models.PlatformKeyScope }},
		{"a person's key with no project", nil, func(_ *models.APIKey, a *models.Actor) {
			a.ProjectID, a.Type = nil, models.HumanActorType
		}, func(uuid.UUID) string { return "" }},
		{"expired", &past, func(*models.APIKey, *models.Actor) {}, func(uuid.UUID) string { return "" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, apiKey, actor := mintedKey(t, secret, tc.expires)
			want := tc.want(*actor.ProjectID)
			tc.change(&apiKey, &actor)
			o := newAuthTestOps(t, secret)
			mock.When(o.apiKeys.GetWithActorByPrefix(mock.AnyContext(), mock.Equal(apiKey.DisplayPrefix))).ThenReturn(&apiKey, &actor, nil)
			got, ok := o.ops.KeyProject(t.Context(), raw)
			if got != want || ok != (want != "") {
				t.Errorf("KeyProject = %q, %v; want %q", got, ok, want)
			}
		})
	}
}
