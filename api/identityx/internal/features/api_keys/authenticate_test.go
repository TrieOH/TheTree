package api_keys

import (
	"context"
	"errors"
	"testing"
	"time"

	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"
	"lib/apikeys"
)

var testSecret = []byte("test-hmac-secret")

func opsOn(w *testseed.World) *Operations {
	return New(Deps{HmacSecret: testSecret, DB: w.DB, Authz: w.Authz, Audit: w.Audit, Tx: w.Tx})
}

func generate(t *testing.T, secret []byte) *apikeys.GeneratedAPIKey {
	t.Helper()
	generated, err := apikeys.GenerateAPIKey("acme", "prod", secret)
	if err != nil {
		t.Fatalf("GenerateAPIKey: %v", err)
	}
	return generated
}

func expiring(at time.Time) func(*sqlc.CreateApiKeyParams) {
	return func(in *sqlc.CreateApiKeyParams) { in.ExpiresAt = &at }
}

// machine is a machine actor of a new project.
func machine(w *testseed.World) *models.Actor {
	project := w.AProject("acme")
	return w.Actor("svc@acme.example", testseed.InProject(project.ID), testseed.OfType(models.MachineActorType))
}

func TestAuthenticateValidKeyShapesIdentity(t *testing.T) {
	w := testseed.New(t)
	generated, actor := generate(t, testSecret), machine(w)
	key := w.APIKey(actor, generated)

	ident, err := opsOn(w).Authenticate(context.Background(), generated.Raw)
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
	if ident.Cred.ID == nil || *ident.Cred.ID != key.ID {
		t.Fatalf("cred id = %v, want %v", ident.Cred.ID, key.ID)
	}
	if ident.Cred.Raw != generated.Raw {
		t.Fatalf("cred raw = %q, want the presented key", ident.Cred.Raw)
	}
}

// HasPassword comes from the actor, not from the key.
func TestAuthenticateSaysWhetherTheActorHasAPassword(t *testing.T) {
	w := testseed.New(t)
	for name, tc := range map[string]struct {
		actor *models.Actor
		want  bool
	}{
		"with one":    {w.Actor("with@acme.example", testseed.WithHash("hash")), true},
		"without one": {w.Actor("without@acme.example"), false},
	} {
		generated := generate(t, testSecret)
		w.APIKey(tc.actor, generated)
		ident, err := opsOn(w).Authenticate(context.Background(), generated.Raw)
		if err != nil || ident.HasPassword != tc.want {
			t.Errorf("%s: got %+v, %v; want has password %v", name, ident, err, tc.want)
		}
	}
}

func TestAuthenticateHmacMismatchRejected(t *testing.T) {
	w := testseed.New(t)
	generated := generate(t, testSecret)
	// The stored row is keyed by the raw key's own prefix, but its hash was
	// computed with a different secret, so verification must fail.
	w.APIKey(machine(w), generated, func(in *sqlc.CreateApiKeyParams) { in.KeyHash = generate(t, []byte("other-secret")).Hash })

	_, err := opsOn(w).Authenticate(context.Background(), generated.Raw)
	if !errors.Is(err, errs.ErrInvalidAPIKey) {
		t.Fatalf("want forbidden, got %v", err)
	}
}

func TestAuthenticateExpiredKeyRejected(t *testing.T) {
	w := testseed.New(t)
	generated := generate(t, testSecret)
	w.APIKey(machine(w), generated, expiring(time.Now().Add(-time.Minute)))

	_, err := opsOn(w).Authenticate(context.Background(), generated.Raw)
	if !errors.Is(err, errs.ErrAPIKeyExpired) {
		t.Fatalf("want forbidden, got %v", err)
	}
}

func TestAuthenticateUnknownKeyRejected(t *testing.T) {
	w := testseed.New(t)
	for name, raw := range map[string]string{
		"never stored": generate(t, testSecret).Raw,
		"odd prefix":   "idk-anything",
		"not a key":    "not-a-key",
	} {
		_, err := opsOn(w).Authenticate(context.Background(), raw)
		if !errors.Is(err, errs.ErrInvalidAPIKey) {
			t.Errorf("%s: want forbidden, got %v", name, err)
		}
	}
}

func TestAuthenticateDeactivatedActorRejected(t *testing.T) {
	w := testseed.New(t)
	generated, actor := generate(t, testSecret), machine(w)
	w.APIKey(actor, generated)
	err := w.DB.DeactivateActor(context.Background(), actor.ID)
	if err != nil {
		t.Fatalf("DeactivateActor: %v", err)
	}

	_, err = opsOn(w).Authenticate(context.Background(), generated.Raw)
	if !errors.Is(err, errs.ErrInvalidAPIKey) {
		t.Fatalf("want forbidden, got %v", err)
	}
}

func TestAuthenticateLookupDBErrorPropagates(t *testing.T) {
	dbErr := errors.New("column project_id does not exist")

	_, err := opsOn(testseed.Broken(t, dbErr)).Authenticate(context.Background(), generate(t, testSecret).Raw)
	if !errors.Is(err, dbErr) {
		t.Fatalf("want db error %v, got %v", dbErr, err)
	}
	if errors.Is(err, errs.ErrInvalidAPIKey) {
		t.Fatalf("db error must not be masked as ErrInvalidAPIKey")
	}
}

func TestKeyProject(t *testing.T) {
	w := testseed.New(t)
	inProject, other, platform := machine(w), w.AProject("other"), w.Actor("human@trieoh.com")
	cases := []struct {
		name  string
		actor *models.Actor
		edits []func(*sqlc.CreateApiKeyParams)
		want  string
	}{
		{"the key's project", inProject, []func(*sqlc.CreateApiKeyParams){func(in *sqlc.CreateApiKeyParams) { in.ProjectID = &other.ID }}, other.ID.String()},
		{"an old key: its actor's project", inProject, nil, inProject.ProjectID.String()},
		{"no project", platform, nil, ""},
		{"expired", inProject, []func(*sqlc.CreateApiKeyParams){expiring(time.Now().Add(-time.Hour))}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			generated := generate(t, testSecret)
			w.APIKey(tc.actor, generated, tc.edits...)
			got, ok := opsOn(w).KeyProject(t.Context(), generated.Raw)
			if got != tc.want || ok != (tc.want != "") {
				t.Errorf("KeyProject = %q, %v; want %q", got, ok, tc.want)
			}
		})
	}
}
