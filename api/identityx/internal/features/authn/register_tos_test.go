package authn

import (
	"context"
	"errors"
	"testing"
	"time"

	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
)

// newTosFixture seeds a project whose current terms are at version, none
// when it's 0.
func newTosFixture(t *testing.T, version int) (*fixture, *models.Project) {
	t.Helper()
	f := newFixture(t)
	project := f.AProject("acme")
	if version > 0 {
		_, err := f.DB.InsertTos(context.Background(), sqlc.InsertTosParams{
			ProjectID: &project.ID, Version: version, Content: "termos", EffectiveAt: time.Now(),
		})
		if err != nil {
			t.Fatalf("seed terms: %v", err)
		}
	}
	return f, project
}

func register(f *fixture, project *models.Project, acceptedTos *bool) error {
	return f.ops.PostRegister(context.Background(), models.IDXRegisterInput{
		Email: "user@acme.com.br", Password: testPassword, ProjectID: &project.ID, AcceptedTos: acceptedTos,
	})
}

func TestRegisterRejectsMissingTosAcceptance(t *testing.T) {
	f, project := newTosFixture(t, 1)
	for name, accepted := range map[string]*bool{"unsaid": nil, "refused": new(false)} {
		err := register(f, project, accepted)
		if !errors.Is(err, errs.ErrTermsNotAccepted) {
			t.Fatalf("%s: registration into a project with terms without accepted_tos must fail, got %v", name, err)
		}
	}
}

func TestRegisterRecordsAcceptanceWhenAccepted(t *testing.T) {
	f, project := newTosFixture(t, 1)

	err := register(f, project, new(true))
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	ledger, err := f.DB.ListTosAcceptances(context.Background(), &project.ID)
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	if len(ledger) != 1 {
		t.Fatal("the acceptance row must be recorded on registration")
	}
	if ledger[0].TosVersion != 1 {
		t.Fatalf("acceptance must pin the current version, got %d", ledger[0].TosVersion)
	}
}

func TestRegisterSkipsTosGateForProjectWithoutTerms(t *testing.T) {
	f, project := newTosFixture(t, 0)

	err := register(f, project, nil)
	if err != nil {
		t.Fatalf("registration without terms must not gate, got %v", err)
	}
}
