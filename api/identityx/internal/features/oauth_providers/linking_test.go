package oauth_providers

import (
	"errors"
	"testing"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"
)

// The sign-in callback never finishes a link flow, whoever holds its state.
func TestCallbackRefusesLinkState(t *testing.T) {
	f := newFixture(t)
	linker := f.Actor("linker@trieoh.com")
	f.state(nil, func(s *sqlc.CreateOAuthLoginStateParams) { s.LinkActorID = &linker.ID })

	_, err := f.callback()
	if !errors.Is(err, errs.ErrOAuthStateMismatch) {
		t.Fatalf("want state mismatch, got %v", err)
	}
	if f.count("actor_external_identities") != 0 {
		t.Fatal("the refused callback linked the provider's account")
	}
}

// A provider account whose email belongs to an existing human is linked to
// that human when the provider vouches for the email.
func TestCallbackLinksVerifiedEmailToExistingAccount(t *testing.T) {
	f := newFixture(t)
	existing := f.Actor(providerEmail, testseed.Verified, testseed.WithHash("hash"))
	f.state(nil)

	actor := f.signsIn(nil)
	if actor.ID != existing.ID {
		t.Fatalf("identity linked to %s, want %s", actor.ID, existing.ID)
	}
	if actor.PasswordHash == nil {
		t.Fatal("a verified account keeps its password")
	}
}

// A disabled provider adds no identity: no sign-up and no link either.
func TestCallbackDisabledProviderLinksNothing(t *testing.T) {
	f := newFixture(t)
	f.Actor(providerEmail, testseed.Verified, testseed.InProject(f.project.ID))
	f.provider(false)
	f.state(&f.project.ID)

	_, err := f.callback()
	if !errors.As(err, new(*errs.ProviderDisabledError)) {
		t.Fatalf("want provider disabled, got %v", err)
	}
	if f.count("actor_external_identities") != 0 {
		t.Fatal("a disabled provider linked an account")
	}
}

func TestIdentityLinkConnectBindsStateToCaller(t *testing.T) {
	f := newFixture(t)
	actor := f.Actor("actor@trieoh.com")
	ctx := testseed.As(actor)

	_, err := f.ops.GetIdentityLinkConnect(ctx, testseed.Caller(ctx), "google")
	if err != nil {
		t.Fatalf("GetIdentityLinkConnect: %v", err)
	}
	if got := f.theState().LinkActorID; got == nil || *got != actor.ID {
		t.Fatalf("link state must be bound to the caller, got %v", got)
	}
}

func TestIdentityLinkRefusesNonHumans(t *testing.T) {
	f := newFixture(t)
	ctx := testseed.As(&models.Actor{ID: uuid.New(), Type: models.ServiceActorType})
	caller := testseed.Caller(ctx)

	_, err := f.ops.GetIdentityLinkConnect(ctx, caller, "google")
	if !errors.Is(err, errs.ErrHumanOnly) {
		t.Fatalf("connect: want human-only, got %v", err)
	}
	_, err = f.ops.ListLinkedIdentities(ctx, caller)
	if !errors.Is(err, errs.ErrHumanOnly) {
		t.Fatalf("list: want human-only, got %v", err)
	}
	err = f.ops.UnlinkIdentity(ctx, caller, "google")
	if !errors.Is(err, errs.ErrHumanOnly) {
		t.Fatalf("unlink: want human-only, got %v", err)
	}
}
