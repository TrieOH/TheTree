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

func expiring(at time.Time) func(*sqlc.CreateApiKeyParams) {
	return func(in *sqlc.CreateApiKeyParams) { in.ExpiresAt = &at }
}

// machine is a machine actor of a new project.
func machine(w *testseed.World) *models.Actor {
	project := w.AProject("acme")
	return w.Actor("svc@acme.example", testseed.InProject(project.ID), testseed.OfType(models.MachineActorType))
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
	user := w.Actor("user@acme.example", testseed.InProject(*inProject.ProjectID))
	cases := []struct {
		name  string
		actor *models.Actor
		edits []func(*sqlc.CreateApiKeyParams)
		want  string
	}{
		{"its actor's project", inProject, nil, inProject.ProjectID.String()},
		{"for another project than its actor's", inProject, []func(*sqlc.CreateApiKeyParams){func(in *sqlc.CreateApiKeyParams) { in.ProjectID = &other.ID }}, ""},
		{"a user's", user, nil, ""},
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
