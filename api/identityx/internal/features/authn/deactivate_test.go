package authn

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/internal/testsetup"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/types"
)

func (f *fixture) deactivate(ctx context.Context, confirm *[]string) error {
	return f.ops.PostDeactivate(ctx, testsetup.Caller(ctx), confirm)
}

// assertDeactivated checks that actor is out: deactivated, and every session
// ended.
func (f *fixture) assertDeactivated(t *testing.T, actor *models.Actor) {
	t.Helper()
	if f.Reload(actor).DeactivatedAt == nil {
		t.Fatal("the actor is still active")
	}
	if f.sessionsEnded(t, actor) == nil {
		t.Fatal("the actor's sessions still work")
	}
}

func TestPostDeactivateBlockedWhenOwningActiveOrganization(t *testing.T) {
	f := newFixture(t)
	actor := f.Actor("actor@trieoh.com")
	f.Org(actor, "acme")

	err := f.deactivate(testsetup.As(actor), nil)
	if !errors.Is(err, errs.ErrActorOwnsActiveOrganizations) {
		t.Fatalf("got %v, want ErrActorOwnsActiveOrganizations", err)
	}
}

func TestPostDeactivatePersonalProjectsConfirmation(t *testing.T) {
	cases := []struct {
		name     string
		provided *[]string
		wantErr  error
	}{
		{name: "nil confirmation", provided: nil, wantErr: errs.ErrProjectNamesConfirmationMismatch},
		{name: "empty confirmation", provided: &[]string{}, wantErr: errs.ErrProjectNamesConfirmationMismatch},
		{name: "missing one project", provided: &[]string{"Alpha"}, wantErr: errs.ErrProjectNamesConfirmationMismatch},
		{name: "wrong case", provided: &[]string{"alpha", "Beta"}, wantErr: errs.ErrProjectNamesConfirmationMismatch},
		{name: "extra project", provided: &[]string{"Alpha", "Beta", "Gamma"}, wantErr: errs.ErrProjectNamesConfirmationMismatch},
		{name: "exact match reverse order with whitespace", provided: &[]string{" Beta ", "Alpha"}, wantErr: nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			actor := f.Actor("actor@trieoh.com")
			for slug, name := range map[string]string{"alpha": "Alpha", "beta": "Beta"} {
				_, err := f.DB.CreateProject(context.Background(), db.CreateProjectParams{
					OwnerID: &actor.ID, BrandSlug: slug, Name: name, Metadata: json.RawMessage(`{}`),
				})
				if err != nil {
					t.Fatalf("create project %s: %v", name, err)
				}
			}

			err := f.deactivate(testsetup.As(actor), tc.provided)
			active := testsetup.Read[int](f.World, `SELECT count(*) FROM projects WHERE owner_id = $1 AND deactivated_at IS NULL`, actor.ID)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("got %v, want %v", err, tc.wantErr)
				}
				if active != 2 || f.Reload(actor).DeactivatedAt != nil {
					t.Fatalf("a refused deactivation left %d projects active", active)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			f.assertDeactivated(t, actor)
			if active != 0 {
				t.Fatalf("%d personal projects are still active", active)
			}
		})
	}
}

// A project's own user owns nothing on the platform, so there is nothing to
// confirm.
func TestPostDeactivateProjectActor(t *testing.T) {
	f := newFixture(t)
	actor := f.Actor("user@acme.com", testsetup.InProject(f.AProject("acme").ID))

	err := f.deactivate(testsetup.As(actor), nil)
	if err != nil {
		t.Fatalf("PostDeactivate: %v", err)
	}
	f.assertDeactivated(t, actor)
}

func TestPostLoginRejectsDeactivatedPastGraceWindow(t *testing.T) {
	f := newFixture(t)
	actor := f.Actor("expired@example.com", signsInWith(t, testPassword))
	project := f.Project(actor, nil, "paused")
	past := time.Now().Add(-31 * 24 * time.Hour)
	f.Exec(`UPDATE actors SET deactivated_at = $2 WHERE id = $1`, actor.ID, past)
	f.Exec(`UPDATE projects SET deactivated_at = $2 WHERE id = $1`, project.ID, past)

	_, err := f.ops.PostLogin(context.Background(), models.IDXLoginInput{Email: types.Email(*actor.Email), Password: testPassword})
	if !errors.Is(err, errs.ErrInvalidCredentials) {
		t.Fatalf("got %v, want ErrInvalidCredentials", err)
	}
	stillOut := testsetup.Read[bool](f.World, `SELECT a.deactivated_at IS NOT NULL AND p.deactivated_at IS NOT NULL
		FROM actors a, projects p WHERE a.id = $1 AND p.id = $2`, actor.ID, project.ID)
	if !stillOut {
		t.Fatal("a refused login brought the account back")
	}
}
