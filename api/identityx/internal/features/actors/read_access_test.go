package actors

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"IdentityX/internal/testsetup"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
)

func ctxIn(projectID uuid.UUID, id uuid.UUID, typ models.ActorType, cred models.CredentialType) context.Context {
	return models.WithIdentity(context.Background(), &models.Identity{
		Sub:  models.Subject{ID: id, ProjectID: &projectID, Type: typ},
		Cred: models.Credential{Type: cred},
	})
}

// A project's end users can't list each other; its backends can.
func TestListActorsIsForBackends(t *testing.T) {
	w := testsetup.New(t)
	ops := New(Deps{DB: w.DB, Authz: w.Authz, Audit: w.Audit})
	project := w.AProject("acme")
	w.Actor("user@acme.com", testsetup.InProject(project.ID))
	cases := []struct {
		name string
		typ  models.ActorType
		cred models.CredentialType
		want error
	}{
		{"human with a token", models.HumanActorType, models.TokenCredentialType, libauthz.ErrInsufficientRole},
		{"human's api key", models.HumanActorType, models.APIKeyCredentialType, libauthz.ErrInsufficientRole},
		{"service with a token", models.ServiceActorType, models.TokenCredentialType, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := ctxIn(project.ID, uuid.New(), tc.typ, tc.cred)
			listed, err := ops.ListActors(ctx, project.ID)
			if !errors.Is(err, tc.want) {
				t.Fatalf("expected %v, got %v", tc.want, err)
			}
			if err == nil && len(listed) != 1 {
				t.Fatalf("listed %d actors, want the project's one", len(listed))
			}
		})
	}
}

func TestEndUserReadsOnlyThemselves(t *testing.T) {
	w := testsetup.New(t)
	ops := New(Deps{DB: w.DB, Authz: w.Authz, Audit: w.Audit})
	project := w.AProject("acme")
	self := w.Actor("self@acme.com", testsetup.InProject(project.ID))
	other := w.Actor("other@acme.com", testsetup.InProject(project.ID))
	ctx := ctxIn(project.ID, self.ID, models.HumanActorType, models.TokenCredentialType)

	got, err := ops.GetActor(ctx, testsetup.Caller(ctx), self.ID, project.ID)
	if err != nil || got.ID != self.ID {
		t.Fatalf("self read: got %v, %v", got, err)
	}
	_, err = ops.GetActor(ctx, testsetup.Caller(ctx), other.ID, project.ID)
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("other read: expected insufficient role, got %v", err)
	}
}

// Platform actors have no project, so no project route reaches them.
func TestGetByIDRefusesPlatformActors(t *testing.T) {
	w := testsetup.New(t)
	ops := New(Deps{DB: w.DB, Authz: w.Authz, Audit: w.Audit})
	project := w.AProject("acme")
	platform := w.Actor("someone@trieoh.com")
	ctx := ctxIn(project.ID, uuid.New(), models.ServiceActorType, models.APIKeyCredentialType)

	_, err := ops.GetActor(ctx, testsetup.Caller(ctx), platform.ID, project.ID)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}
