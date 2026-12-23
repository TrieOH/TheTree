package oauth_providers

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"

	"github.com/ovechkin-dm/mockio/v2/mock"
)

func humanCtx(actorID uuid.UUID) context.Context {
	return models.WithIdentity(context.Background(), &models.Identity{
		Sub:  models.Subject{ID: actorID, Type: models.HumanActorType},
		Cred: models.Credential{Type: models.TokenCredentialType},
	})
}

// The sign-in callback never finishes a link flow, whoever holds its state.
func TestCallbackRefusesLinkState(t *testing.T) {
	ops, r := newOAuthOps(t)
	ops.PlatformCreds = platformGoogle
	state := envState()
	linker := new(uuid.New())
	state.LinkActorID = linker
	mock.When(r.states.GetByState(mock.AnyContext(), mock.Equal(state.State))).ThenReturn(&state, nil)
	mock.When(r.states.DeleteState(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(nil)

	_, err := ops.Callback(context.Background(), "google", "code", "state-token")
	if !errors.Is(err, errs.ErrOAuthStateMismatch) {
		t.Fatalf("want state mismatch, got %v", err)
	}
	_, _ = mock.Verify(r.external, mock.Never()).GetByProviderAndSubject(mock.AnyContext(), mock.Any[string](), mock.Any[string](), mock.Any[*uuid.UUID]())
}

// A provider account whose email belongs to an existing human is linked to
// that human when the provider vouches for the email.
func TestCallbackLinksVerifiedEmailToExistingAccount(t *testing.T) {
	pair := mintPair(t)
	ops, r := newOAuthOps(t)
	ops.PlatformCreds = platformGoogle
	state := envState()
	now := new(time.Now())
	existing := pair.actor
	existing.VerifiedAt = now
	hash := new("hash")
	existing.PasswordHash = hash
	mock.When(r.states.GetByState(mock.AnyContext(), mock.Equal(state.State))).ThenReturn(&state, nil)
	mock.When(r.states.DeleteState(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(nil)
	mock.When(r.external.GetByProviderAndSubject(mock.AnyContext(), mock.Equal("google"), mock.Equal("subject-1"), mock.Equal(state.ProjectID))).
		ThenReturn(nil, database.ErrNotFound)
	mock.When(r.actors.GetByEmail(mock.AnyContext(), mock.Equal("user@example.com"), mock.Equal(state.ProjectID))).
		ThenReturn(&existing, nil)
	created := mock.Captor[models.ActorExternalIdentities]()
	mock.When(r.external.Create(mock.AnyContext(), created.Capture())).
		ThenAnswer(func(args []any) []any {
			e := new(args[1].(models.ActorExternalIdentities))
			return []any{e, nil}
		})
	mock.When(r.keys.GetActive(mock.AnyContext(), mock.Equal(models.SigningCryptoKeyType), mock.Any[*uuid.UUID]())).
		ThenReturn(&pair.key, nil)

	out, err := ops.Callback(context.Background(), "google", "code", "state-token")
	if err != nil {
		t.Fatalf("Callback: %v", err)
	}
	if !out.HasPassword {
		t.Fatal("a verified account keeps its password")
	}
	if created.Last().ActorID != existing.ID {
		t.Fatalf("identity linked to %s, want %s", created.Last().ActorID, existing.ID)
	}
	_, _ = mock.Verify(r.actors, mock.Never()).Register(mock.AnyContext(), mock.Any[models.Actor]())
	_ = mock.Verify(r.actors, mock.Never()).ClearPasswordAndVerify(mock.AnyContext(), mock.Any[uuid.UUID]())
}

// A disabled provider adds no identity: no sign-up and no link either.
func TestCallbackDisabledProviderLinksNothing(t *testing.T) {
	projectID := uuid.New()
	ops, r := newOAuthOps(t)
	state := projectState(projectID)
	mock.When(r.states.GetByState(mock.AnyContext(), mock.Equal(state.State))).ThenReturn(&state, nil)
	mock.When(r.states.DeleteState(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(nil)
	mock.When(r.providers.GetByProjectAndProvider(mock.AnyContext(), mock.Equal(projectID), mock.Equal(models.GoogleIdentityProvider))).
		ThenReturn(&models.ProjectOAuthProviders{
			ID: uuid.New(), ProjectID: projectID, Provider: models.GoogleIdentityProvider,
			ClientID: "proj-client-id", EncryptedClientSecret: encryptedProjectSecret(t), Enabled: false,
		}, nil)
	mock.When(r.external.GetByProviderAndSubject(mock.AnyContext(), mock.Any[string](), mock.Any[string](), mock.Any[*uuid.UUID]())).
		ThenReturn(nil, database.ErrNotFound)

	_, err := ops.Callback(context.Background(), "google", "code", "state-token")
	if !errors.As(err, new(*errs.ProviderDisabledError)) {
		t.Fatalf("want provider disabled, got %v", err)
	}
	_, _ = mock.Verify(r.actors, mock.Never()).GetByEmail(mock.AnyContext(), mock.Any[string](), mock.Any[*uuid.UUID]())
}

func TestIdentityLinkConnectBindsStateToCaller(t *testing.T) {
	ops, r := newOAuthOps(t)
	ops.PlatformCreds = platformGoogle
	actor := testActor()
	mock.When(r.actors.GetByID(mock.AnyContext(), mock.Equal(actor.ID))).ThenReturn(&actor, nil)
	created := mock.Captor[models.OAuthLoginState]()
	mock.When(r.states.CreateState(mock.AnyContext(), created.Capture())).
		ThenAnswer(func(args []any) []any {
			s := new(args[1].(models.OAuthLoginState))
			return []any{s, nil}
		})

	_, err := ops.GetIdentityLinkConnect(humanCtx(actor.ID), "google")
	if err != nil {
		t.Fatalf("GetIdentityLinkConnect: %v", err)
	}
	if got := created.Last().LinkActorID; got == nil || *got != actor.ID {
		t.Fatalf("link state must be bound to the caller, got %v", got)
	}
}

func TestIdentityLinkRefusesNonHumans(t *testing.T) {
	ops, _ := newOAuthOps(t)
	ctx := models.WithIdentity(context.Background(), &models.Identity{
		Sub:  models.Subject{ID: uuid.New(), Type: models.ServiceActorType},
		Cred: models.Credential{Type: models.APIKeyCredentialType},
	})
	_, err := ops.GetIdentityLinkConnect(ctx, "google")
	if !errors.Is(err, errs.ErrHumanOnly) {
		t.Fatalf("connect: want human-only, got %v", err)
	}
	_, err = ops.ListLinkedIdentities(ctx)
	if !errors.Is(err, errs.ErrHumanOnly) {
		t.Fatalf("list: want human-only, got %v", err)
	}
	err = ops.UnlinkIdentity(ctx, "google")
	if !errors.Is(err, errs.ErrHumanOnly) {
		t.Fatalf("unlink: want human-only, got %v", err)
	}
}
