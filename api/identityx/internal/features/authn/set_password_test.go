package authn

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"IdentityX/errs"
	"IdentityX/models"
	"IdentityX/ports"

	"github.com/ovechkin-dm/mockio/v2/mock"
)

func flaggedHumanCtx(actorID uuid.UUID) context.Context {
	return models.WithIdentity(context.Background(), &models.Identity{
		Sub:                   models.Subject{ID: actorID, Type: models.HumanActorType},
		Cred:                  models.Credential{Type: models.TokenCredentialType},
		PasswordSetupRequired: true,
	})
}

func TestSetPasswordRefusesAnAccountWithAPassword(t *testing.T) {
	ctrl := mock.NewMockController(t)
	actors := mock.Mock[ports.ActorRepo](ctrl)
	actor := testActor()
	hash := new("existing")
	actor.PasswordHash = hash
	_ = mock.When(actors.GetByID(mock.AnyContext(), mock.Equal(actor.ID))).ThenReturn(&actor, nil)

	_, err := emailOps(t, ctrl, actors, nil).PostSetPassword(flaggedHumanCtx(actor.ID), models.SetPasswordInput{Password: "S3curePassw0rd!"})
	if !errors.Is(err, errs.ErrPasswordAlreadySet) {
		t.Fatalf("want password-already-set, got %v", err)
	}
	_, _ = mock.Verify(actors, mock.Never()).SetPasswordHashIfUnset(mock.AnyContext(), mock.Any[uuid.UUID](), mock.Any[string]())
}

// Two concurrent set-password calls both see no password; the conditional
// update lets only one through.
func TestSetPasswordLosesTheRaceToAConcurrentSet(t *testing.T) {
	ctrl := mock.NewMockController(t)
	actors := mock.Mock[ports.ActorRepo](ctrl)
	actor := testActor()
	_ = mock.When(actors.GetByID(mock.AnyContext(), mock.Equal(actor.ID))).ThenReturn(&actor, nil)
	_ = mock.When(actors.SetPasswordHashIfUnset(mock.AnyContext(), mock.Equal(actor.ID), mock.Any[string]())).ThenReturn(false, nil)

	_, err := emailOps(t, ctrl, actors, nil).PostSetPassword(flaggedHumanCtx(actor.ID), models.SetPasswordInput{Password: "S3curePassw0rd!"})
	if !errors.Is(err, errs.ErrPasswordAlreadySet) {
		t.Fatalf("want password-already-set, got %v", err)
	}
}

func TestSetPasswordIsHumanOnly(t *testing.T) {
	ctrl := mock.NewMockController(t)
	ctx := models.WithIdentity(context.Background(), &models.Identity{
		Sub:  models.Subject{ID: uuid.New(), Type: models.ServiceActorType},
		Cred: models.Credential{Type: models.APIKeyCredentialType},
	})
	_, err := emailOps(t, ctrl, mock.Mock[ports.ActorRepo](ctrl), nil).PostSetPassword(ctx, models.SetPasswordInput{Password: "S3curePassw0rd!"})
	if !errors.Is(err, errs.ErrHumanOnly) {
		t.Fatalf("want human-only, got %v", err)
	}
}

// Introspect reads has_password from the token, and re-reads the actor
// only for a token flagged as needing a password.
func TestIntrospectHasPassword(t *testing.T) {
	ctrl := mock.NewMockController(t)
	actors := mock.Mock[ports.ActorRepo](ctrl)
	ops := emailOps(t, ctrl, actors, nil)
	actor := testActor()

	plain := models.WithIdentity(context.Background(), &models.Identity{
		Sub: models.Subject{ID: actor.ID, Type: models.HumanActorType}, Cred: models.Credential{Type: models.TokenCredentialType}, HasPassword: true,
	})
	got, err := ops.GetIntrospect(plain)
	if err != nil || !got.HasPassword {
		t.Fatalf("want has_password from the token, got %+v %v", got, err)
	}
	_, _ = mock.Verify(actors, mock.Never()).GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())

	hash := new("set-since")
	actor.PasswordHash = hash
	_ = mock.When(actors.GetByID(mock.AnyContext(), mock.Equal(actor.ID))).ThenReturn(&actor, nil)
	got, err = ops.GetIntrospect(flaggedHumanCtx(actor.ID))
	if err != nil || !got.HasPassword {
		t.Fatalf("a flagged token must reflect a password set since, got %+v %v", got, err)
	}
}
