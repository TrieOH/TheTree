package api_keys

import (
	"context"
	"errors"
	"testing"
	"time"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/internal/testsetup"
	"IdentityX/models"
	"lib/apikeys"
)

var testSecret = []byte("test-hmac-secret")

func opsOn(w *testsetup.World) *Operations {
	return New(Deps{HmacSecret: testSecret, DB: w.DB, Authz: w.Authz, Audit: w.Audit})
}

func generate(t *testing.T, secret []byte) *apikeys.GeneratedAPIKey {
	t.Helper()
	generated, err := apikeys.GenerateAPIKey("acme", "prod", secret)
	if err != nil {
		t.Fatalf("GenerateAPIKey: %v", err)
	}
	return generated
}

func expiring(at time.Time) func(*db.CreateApiKeyParams) {
	return func(in *db.CreateApiKeyParams) { in.ExpiresAt = &at }
}

// machine is a machine actor of a new project.
func machine(w *testsetup.World) *models.Actor {
	project := w.AProject("acme")
	return w.Actor("svc@acme.example", testsetup.InProject(project.ID), testsetup.OfType(models.MachineActorType))
}

func TestAuthenticateLookupDBErrorPropagates(t *testing.T) {
	dbErr := errors.New("column project_id does not exist")

	_, err := opsOn(testsetup.Broken(t, dbErr)).Authenticate(context.Background(), generate(t, testSecret).Raw)
	if !errors.Is(err, dbErr) {
		t.Fatalf("want db error %v, got %v", dbErr, err)
	}
	if errors.Is(err, errs.ErrInvalidAPIKey) {
		t.Fatalf("db error must not be masked as ErrInvalidAPIKey")
	}
}

func TestKeyProject(t *testing.T) {
	w := testsetup.New(t)
	inProject, other, platform := machine(w), w.AProject("other"), w.Actor("human@trieoh.com")
	user := w.Actor("user@acme.example", testsetup.InProject(*inProject.ProjectID))
	cases := []struct {
		name  string
		actor *models.Actor
		edits []func(*db.CreateApiKeyParams)
		want  string
	}{
		{"its actor's project", inProject, nil, inProject.ProjectID.String()},
		{"for another project than its actor's", inProject, []func(*db.CreateApiKeyParams){func(in *db.CreateApiKeyParams) { in.ProjectID = &other.ID }}, ""},
		{"a user's", user, nil, ""},
		{"no project", platform, nil, ""},
		{"expired", inProject, []func(*db.CreateApiKeyParams){expiring(time.Now().Add(-time.Hour))}, ""},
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
