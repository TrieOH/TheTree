package oauth_providers

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/models"
	"IdentityX/ports"
	"lib/oauth"

	"github.com/TrieOH/ts/kit/database"

	"github.com/ovechkin-dm/mockio/v2/mock"
)

func TestUpdateExistingIdentityReactivatesWithinGraceWindow(t *testing.T) {
	ctrl := mock.NewMockController(t)
	actors := mock.Mock[ports.ActorRepo](ctrl)
	projects := mock.Mock[ports.ProjectRepo](ctrl)
	external := mock.Mock[ports.ExternalIdentitiesRepo](ctrl)

	actorID := uuid.New()
	withinGrace := new(time.Now().Add(-5 * 24 * time.Hour))
	actor := &models.Actor{
		ID:            actorID,
		Type:          models.HumanActorType,
		DeactivatedAt: withinGrace,
	}
	ident := &models.ActorExternalIdentities{
		ID:       uuid.New(),
		ActorID:  actorID,
		Provider: models.GoogleIdentityProvider,
		Subject:  "sub-123",
	}

	_ = mock.When(actors.GetByID(mock.AnyContext(), mock.Equal(actorID))).ThenReturn(actor, nil)
	_ = mock.When(actors.Reactivate(mock.AnyContext(), mock.Equal(actorID))).ThenReturn(nil)
	_ = mock.When(projects.ReactivatePersonalByOwner(mock.AnyContext(), mock.Equal(actorID))).ThenReturn(nil)
	_ = mock.When(external.UpdateTokens(mock.AnyContext(), mock.Any[models.ActorExternalIdentities](), mock.Any[*uuid.UUID]())).
		ThenReturn(ident, nil)

	ops := New(Deps{
		Actors:   actors,
		Projects: projects,
		External: external,
		Tx:       database.NoTx{},
	})

	got, err := ops.updateExistingIdentity(
		context.Background(),
		"google",
		&oauth.UserInfo{Sub: json.RawMessage(`"sub-123"`), Email: "u@example.com"},
		ident,
		"enc-access",
		nil,
		nil,
		nil,
	)
	if err != nil {
		t.Fatalf("updateExistingIdentity: %v", err)
	}
	if got.DeactivatedAt != nil {
		t.Fatalf("expected reactivated actor to have nil DeactivatedAt, got %v", got.DeactivatedAt)
	}
	_ = mock.Verify(actors, mock.Once()).Reactivate(mock.AnyContext(), mock.Equal(actorID))
	_ = mock.Verify(projects, mock.Once()).ReactivatePersonalByOwner(mock.AnyContext(), mock.Equal(actorID))
	_, _ = mock.Verify(external, mock.Once()).UpdateTokens(mock.AnyContext(), mock.Any[models.ActorExternalIdentities](), mock.Any[*uuid.UUID]())
}

func TestUpdateExistingIdentityRejectsPastGraceWindow(t *testing.T) {
	ctrl := mock.NewMockController(t)
	actors := mock.Mock[ports.ActorRepo](ctrl)
	projects := mock.Mock[ports.ProjectRepo](ctrl)
	external := mock.Mock[ports.ExternalIdentitiesRepo](ctrl)

	actorID := uuid.New()
	pastGrace := new(time.Now().Add(-31 * 24 * time.Hour))
	actor := &models.Actor{
		ID:            actorID,
		Type:          models.HumanActorType,
		DeactivatedAt: pastGrace,
	}
	ident := &models.ActorExternalIdentities{
		ID:       uuid.New(),
		ActorID:  actorID,
		Provider: models.GoogleIdentityProvider,
		Subject:  "sub-expired",
	}

	_ = mock.When(actors.GetByID(mock.AnyContext(), mock.Equal(actorID))).ThenReturn(actor, nil)

	ops := New(Deps{
		Actors:   actors,
		Projects: projects,
		External: external,
		Tx:       database.NoTx{},
	})

	_, err := ops.updateExistingIdentity(
		context.Background(),
		"google",
		&oauth.UserInfo{Sub: json.RawMessage(`"sub-expired"`), Email: "expired@example.com"},
		ident,
		"enc-access",
		nil,
		nil,
		nil,
	)
	if !errors.Is(err, errs.ErrInvalidCredentials) {
		t.Fatalf("got %v, want ErrInvalidCredentials", err)
	}
	_ = mock.Verify(actors, mock.Never()).Reactivate(mock.AnyContext(), mock.Any[uuid.UUID]())
	_ = mock.Verify(projects, mock.Never()).ReactivatePersonalByOwner(mock.AnyContext(), mock.Any[uuid.UUID]())
	_, _ = mock.Verify(external, mock.Never()).UpdateTokens(mock.AnyContext(), mock.Any[models.ActorExternalIdentities](), mock.Any[*uuid.UUID]())
}
