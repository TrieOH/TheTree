package authn

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/authz"
	"IdentityX/internal/emails"
	"IdentityX/internal/features/tos"
	"IdentityX/internal/tokens"
	"IdentityX/models"
	"IdentityX/ports"

	"github.com/TrieOH/ts/kit/database"

	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

// stubRegisterTos builds authn ops whose tos service reports the given
// current terms, and returns the mocks the test asserts against.
func stubRegisterTos(t *testing.T, ctrl *matchers.MockController, projectID uuid.UUID, current *models.TermsOfService) (*Operations, ports.TosRepo) {
	t.Helper()

	projects := mock.Mock[ports.ProjectRepo](ctrl)
	_ = mock.When(projects.GetByID(mock.AnyContext(), mock.Equal(projectID))).
		ThenReturn(&models.Project{ID: projectID}, nil)

	actors := mock.Mock[ports.ActorRepo](ctrl)
	_ = mock.When(actors.Register(mock.AnyContext(), mock.Any[models.Actor]())).
		ThenAnswer(func(args []any) []any {
			a := args[1].(models.Actor)
			return []any{&models.Actor{ID: uuid.New(), Email: a.Email, Type: a.Type}, nil}
		})

	tosRepo := mock.Mock[ports.TosRepo](ctrl)
	_ = mock.When(tosRepo.GetCurrent(mock.AnyContext(), mock.Equal(projectID))).
		ThenReturn(current, nil)

	sender := mock.Mock[ports.EmailSender](ctrl)
	_ = mock.When(sender.SendVerify(mock.AnyContext(), mock.Any[*models.Actor](), mock.Any[*models.Project]())).
		ThenReturn(nil)

	tosOps := tos.New(tos.Deps{
		Tos:      tosRepo,
		Projects: projects,
		Actors:   actors,
		Authz:    authz.New(mock.Mock[ports.OrganizationRepo](ctrl), projects, mock.Mock[ports.PlatformRolesRepo](ctrl)),
		Notifier: emails.NewTosNotifier(mock.Mock[emails.Enqueuer](ctrl)),
	})
	ops := New(Deps{
		Actors:        actors,
		Projects:      projects,
		PlatformRoles: mock.Mock[ports.PlatformRolesRepo](ctrl),
		Tokens:        tokens.NewManager(mock.Mock[ports.CryptoKeysRepo](ctrl), mock.Mock[ports.BlacklistRepo](ctrl), mock.Mock[ports.ActorRepo](ctrl), mock.Mock[ports.ProjectRepo](ctrl), tokens.Config{}),
		ActionTokens:  actionMgr(mock.Mock[ports.ActionTokenRepo](ctrl)),
		EmailSender:   sender,
		Tos:           tosOps,
		Tx:            database.NoTx{},
	})
	return ops, tosRepo
}

func TestRegisterRejectsMissingTosAcceptance(t *testing.T) {
	ctrl := mock.NewMockController(t)
	projectID := uuid.New()
	current := &models.TermsOfService{ID: uuid.New(), ProjectID: projectID, Version: 1, Content: "termos v1"}
	ops, _ := stubRegisterTos(t, ctrl, projectID, current)
	err := ops.Register(context.Background(), models.IDXRegisterInput{
		Email:     "user@acme.com.br",
		Password:  "S3curePassw0rd!",
		ProjectID: &projectID,
	})
	if err == nil || !errors.Is(err, errs.ErrTermsNotAccepted) {
		t.Fatalf("registration into a project with terms without accepted_tos must fail, got %v", err)
	}
}

func TestRegisterRecordsAcceptanceWhenAccepted(t *testing.T) {
	ctrl := mock.NewMockController(t)
	projectID := uuid.New()
	current := &models.TermsOfService{ID: uuid.New(), ProjectID: projectID, Version: 1, Content: "termos v1"}
	ops, tosRepo := stubRegisterTos(t, ctrl, projectID, current)

	var recorded *models.TosAcceptance
	_ = mock.When(tosRepo.RecordAcceptance(mock.AnyContext(), mock.Any[models.TosAcceptance]())).
		ThenAnswer(func(args []any) []any {
			r := new(args[1].(models.TosAcceptance))
			recorded = r
			return []any{recorded, nil}
		})

	err := ops.Register(context.Background(), models.IDXRegisterInput{
		Email:       "user@acme.com.br",
		Password:    "S3curePassw0rd!",
		AcceptedTos: true,
		ProjectID:   &projectID,
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if recorded == nil {
		t.Fatal("the acceptance row must be recorded on registration")
	}
	if recorded.TosVersion != 1 {
		t.Fatalf("acceptance must pin the current version, got %d", recorded.TosVersion)
	}
}

func TestRegisterSkipsTosGateForProjectWithoutTerms(t *testing.T) {
	ctrl := mock.NewMockController(t)
	projectID := uuid.New()
	ops, tosRepo := stubRegisterTos(t, ctrl, projectID, nil)

	// v0: GetCurrent answers not-found; CurrentTos maps it to nil.
	_ = mock.When(tosRepo.GetCurrent(mock.AnyContext(), mock.Equal(projectID))).
		ThenReturn(nil, database.ErrNotFound)

	err := ops.Register(context.Background(), models.IDXRegisterInput{
		Email:     "user@acme.com.br",
		Password:  "S3curePassw0rd!",
		ProjectID: &projectID,
	})
	if err != nil {
		t.Fatalf("registration without terms must not gate, got %v", err)
	}
}
