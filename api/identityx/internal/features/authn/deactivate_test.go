package authn

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/tokens"
	"IdentityX/models"
	"IdentityX/ports"
	"lib/crypto"

	"github.com/TrieOH/ts/kit/database"

	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

func authCtx(actorID uuid.UUID, projectID *uuid.UUID, actorType models.ActorType) context.Context {
	return models.WithIdentity(context.Background(), &models.Identity{
		Sub: models.Subject{
			ID:        actorID,
			ProjectID: projectID,
			Type:      actorType,
		},
		Cred: models.Credential{Type: models.TokenCredentialType},
	})
}

type deactivateStubs struct {
	ops       *Operations
	actors    ports.ActorRepo
	orgs      ports.OrganizationRepo
	projects  ports.ProjectRepo
	blacklist ports.BlacklistRepo
}

func newDeactivateStubs(t *testing.T, ctrl *matchers.MockController) deactivateStubs {
	t.Helper()
	actors := mock.Mock[ports.ActorRepo](ctrl)
	orgs := mock.Mock[ports.OrganizationRepo](ctrl)
	projects := mock.Mock[ports.ProjectRepo](ctrl)
	blacklist := mock.Mock[ports.BlacklistRepo](ctrl)

	tokMgr := tokens.NewManager(
		mock.Mock[ports.CryptoKeysRepo](ctrl),
		blacklist,
		actors,
		projects,
		tokens.Config{RefreshTTL: 7 * 24 * time.Hour},
	)

	ops := New(Deps{
		Actors:   actors,
		Projects: projects,
		Orgs:     orgs,
		Tokens:   tokMgr,
		Tx:       database.NoTx{},
	})
	return deactivateStubs{
		ops:       ops,
		actors:    actors,
		orgs:      orgs,
		projects:  projects,
		blacklist: blacklist,
	}
}

func TestPostDeactivateRejectsNonHuman(t *testing.T) {
	ctrl := mock.NewMockController(t)
	s := newDeactivateStubs(t, ctrl)

	for _, actorType := range []models.ActorType{models.ServiceActorType, models.MachineActorType} {
		err := s.ops.PostDeactivate(authCtx(uuid.New(), nil, actorType), nil)
		if !errors.Is(err, errs.ErrHumanOnly) {
			t.Fatalf("actorType=%s: got %v, want ErrHumanOnly", actorType, err)
		}
	}
}

func TestPostDeactivateBlockedWhenOwningActiveOrganization(t *testing.T) {
	ctrl := mock.NewMockController(t)
	s := newDeactivateStubs(t, ctrl)
	actorID := uuid.New()

	_ = mock.When(s.actors.GetByID(mock.AnyContext(), mock.Equal(actorID))).
		ThenReturn(&models.Actor{ID: actorID, Type: models.HumanActorType}, nil)
	_ = mock.When(s.orgs.OwnsActiveOrganization(mock.AnyContext(), mock.Equal(actorID))).
		ThenReturn(true, nil)

	err := s.ops.PostDeactivate(authCtx(actorID, nil, models.HumanActorType), nil)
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
			ctrl := mock.NewMockController(t)
			s := newDeactivateStubs(t, ctrl)
			actorID := uuid.New()

			_ = mock.When(s.actors.GetByID(mock.AnyContext(), mock.Equal(actorID))).
				ThenReturn(&models.Actor{ID: actorID, Type: models.HumanActorType}, nil)
			_ = mock.When(s.orgs.OwnsActiveOrganization(mock.AnyContext(), mock.Equal(actorID))).
				ThenReturn(false, nil)
			_ = mock.When(s.projects.ListOwned(mock.AnyContext(), mock.Equal(actorID))).
				ThenReturn([]models.Project{
					{ID: uuid.New(), OwnerID: actorID, Name: "Alpha"},
					{ID: uuid.New(), OwnerID: actorID, Name: "Beta"},
				}, nil)

			if tc.wantErr == nil {
				_ = mock.When(s.actors.Deactivate(mock.AnyContext(), mock.Equal(actorID))).ThenReturn(nil)
				_ = mock.When(s.projects.DeactivatePersonalByOwner(mock.AnyContext(), mock.Equal(actorID))).ThenReturn(nil)
				_ = mock.When(s.blacklist.Put(mock.AnyContext(), mock.Any[models.BlacklistEntry]())).ThenReturn(nil)
			}

			err := s.ops.PostDeactivate(authCtx(actorID, nil, models.HumanActorType), tc.provided)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("got %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			_ = mock.Verify(s.actors, mock.Once()).Deactivate(mock.AnyContext(), mock.Equal(actorID))
			_ = mock.Verify(s.projects, mock.Once()).DeactivatePersonalByOwner(mock.AnyContext(), mock.Equal(actorID))
			_ = mock.Verify(s.blacklist, mock.Once()).Put(mock.AnyContext(), mock.Any[models.BlacklistEntry]())
		})
	}
}

func TestPostDeactivateProjectActorSkipsOrgAndProjectChecks(t *testing.T) {
	ctrl := mock.NewMockController(t)
	s := newDeactivateStubs(t, ctrl)
	actorID := uuid.New()
	projID := new(uuid.New())

	_ = mock.When(s.actors.GetByID(mock.AnyContext(), mock.Equal(actorID))).
		ThenReturn(&models.Actor{ID: actorID, ProjectID: projID, Type: models.HumanActorType}, nil)
	_ = mock.When(s.actors.Deactivate(mock.AnyContext(), mock.Equal(actorID))).ThenReturn(nil)
	_ = mock.When(s.blacklist.Put(mock.AnyContext(), mock.Any[models.BlacklistEntry]())).ThenReturn(nil)

	err := s.ops.PostDeactivate(authCtx(actorID, projID, models.HumanActorType), nil)
	if err != nil {
		t.Fatalf("PostDeactivate: %v", err)
	}
	_, _ = mock.Verify(s.orgs, mock.Never()).OwnsActiveOrganization(mock.AnyContext(), mock.Any[uuid.UUID]())
	_, _ = mock.Verify(s.projects, mock.Never()).ListOwned(mock.AnyContext(), mock.Any[uuid.UUID]())
	_ = mock.Verify(s.actors, mock.Once()).Deactivate(mock.AnyContext(), mock.Equal(actorID))
	_ = mock.Verify(s.blacklist, mock.Once()).Put(mock.AnyContext(), mock.Any[models.BlacklistEntry]())
}

func TestPostLoginRejectsDeactivatedPastGraceWindow(t *testing.T) {
	ctrl := mock.NewMockController(t)
	s := newDeactivateStubs(t, ctrl)
	actorID := uuid.New()
	email := "expired@example.com"
	password := "S3curePassw0rd!"
	hash, err := crypto.Hash(password, crypto.Default)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	pastGrace := new(time.Now().Add(-31 * 24 * time.Hour))

	_ = mock.When(s.actors.GetByEmail(mock.AnyContext(), mock.Equal(email), mock.Any[*uuid.UUID]())).
		ThenReturn(&models.Actor{
			ID:            actorID,
			Email:         &email,
			PasswordHash:  &hash,
			Type:          models.HumanActorType,
			DeactivatedAt: pastGrace,
		}, nil)

	_, err = s.ops.PostLogin(context.Background(), models.IDXLoginInput{Email: email, Password: password})
	if !errors.Is(err, errs.ErrInvalidCredentials) {
		t.Fatalf("got %v, want ErrInvalidCredentials", err)
	}
	_ = mock.Verify(s.actors, mock.Never()).Reactivate(mock.AnyContext(), mock.Any[uuid.UUID]())
	_ = mock.Verify(s.projects, mock.Never()).ReactivatePersonalByOwner(mock.AnyContext(), mock.Any[uuid.UUID]())
}
