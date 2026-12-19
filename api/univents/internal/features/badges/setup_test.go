package badges_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"

	libjobs "github.com/TrieOH/ts/kit/jobs"

	"univents/internal/authz"
	badges "univents/internal/features/badges"
	"univents/models"
	"univents/ports"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

// newOps builds a badges Operations with mocked ports. The caller wires the
// behaviors it cares about; un-mocked methods return zero values. jobs may be
// nil: a Jobs mock that accepts every job is used instead.
func newOps(
	t *testing.T, ctrl *matchers.MockController,
	templates ports.BadgeTemplateRepo,
	emissions ports.BadgeEmissionRepo,
	registrations ports.RegistrationRepo,
	editions ports.EditionRepo,
	events ports.EventRepo,
	jobs badges.Jobs,
) *badges.Operations {
	t.Helper()
	return newOpsWithDeps(t, templates, emissions, registrations, editions, events, actorsWith(t), jobs, mock.Mock[ports.EventRepo](ctrl))
}

// newOpsWithAuthz is newOps with control over the event repo used by authz
// (stub GetRole to a role that passes feature checks).
func newOpsWithAuthz(
	t *testing.T,
	templates ports.BadgeTemplateRepo,
	emissions ports.BadgeEmissionRepo,
	editions ports.EditionRepo,
	authzEvents ports.EventRepo,
) *badges.Operations {
	t.Helper()
	return newOpsWithDeps(t, templates, emissions, nil, editions, nil, actorsWith(t), nil, authzEvents)
}

// newOpsWithDeps is the full constructor: everything newOps provides plus the
// actor resolver (the profile-badges gift claim needs the account email) and
// the authz event repo.
func newOpsWithDeps(
	t *testing.T,
	templates ports.BadgeTemplateRepo,
	emissions ports.BadgeEmissionRepo,
	registrations ports.RegistrationRepo,
	editions ports.EditionRepo,
	events ports.EventRepo,
	actors ports.ActorResolver,
	jobs badges.Jobs,
	authzEvents ports.EventRepo,
) *badges.Operations {
	t.Helper()
	if jobs == nil {
		jobs = mock.Mock[badges.Jobs](mock.NewMockController(t))
	}
	return badges.New(badges.Deps{
		Repo:          templates,
		Emissions:     emissions,
		Registrations: registrations,
		Editions:      editions,
		Events:        events,
		Actors:        actors,
		Jobs:          jobs,
		AppURL:        "https://events.test",
		Authz:         authz.New(authzEvents),
	})
}

// recordJobs is a Jobs whose captor holds every enqueued job.
func recordJobs(t *testing.T) (badges.Jobs, matchers.ArgumentCaptor[libjobs.Job]) {
	t.Helper()
	jobs := mock.Mock[badges.Jobs](mock.NewMockController(t))
	enqueued := mock.Captor[libjobs.Job]()
	_ = mock.When(jobs.EnqueueAfter(mock.AnyContext(), enqueued.Capture(), mock.Any[time.Duration]())).ThenReturn(nil)
	return jobs, enqueued
}

// actorsWith is an actor resolver knowing only accounts, by id: any other
// id or email has none (ports.ErrActorNotFound), so the claim
// short-circuits unless seeded.
func actorsWith(t *testing.T, accounts ...*idx.Actor) ports.ActorResolver {
	t.Helper()
	actors := mock.Mock[ports.ActorResolver](mock.NewMockController(t))
	for _, a := range accounts {
		_ = mock.When(actors.GetByID(mock.AnyContext(), mock.Equal(a.ID))).ThenReturn(a, nil)
	}
	_ = mock.When(actors.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(nil, ports.ErrActorNotFound)
	_ = mock.When(actors.GetByEmail(mock.AnyContext(), mock.Any[string]())).ThenReturn(nil, ports.ErrActorNotFound)
	return actors
}

// ownerCtx returns a context with an authenticated identity for feature tests
// that pass through RequireIdentity.
func ownerCtx() context.Context {
	return idx.WithIdentity(context.Background(), &idx.Identity{
		Sub: idx.Subject{ID: uuid.New()},
	})
}

func view(
	id, editionID, userID uuid.UUID,
	origin models.BadgeEmissionOrigin,
	editionName string,
	endsAt time.Time,
	eventName string,
	ticketTypeID *uuid.UUID,
	ticketName *string,
) models.BadgeEmissionView {
	return models.BadgeEmissionView{
		ID: id, EditionID: editionID, UserID: userID,
		Origin: origin, Status: models.BadgeEmissionStatusActive,
		EmittedAt:    time.Now(),
		EditionName:  editionName,
		EndsAt:       endsAt,
		EventName:    eventName,
		TicketTypeID: ticketTypeID,
		TicketName:   ticketName,
	}
}
