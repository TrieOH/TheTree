package certifications_test

import (
	"context"
	"testing"
	"uuid"

	"univents/internal/authz"
	certifications "univents/internal/features/certifications"
	"univents/ports"

	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

// ownerCtx returns a context with an authenticated identity for feature tests
// that pass through RequireIdentity.
func ownerCtx() context.Context {
	return idx.WithIdentity(context.Background(), &idx.Identity{
		Sub: idx.Subject{ID: uuid.New()},
	})
}

// recordJobs is a Jobs whose captor holds every Enqueue (the emit
// endpoint's only job use).
func recordJobs(t *testing.T) (certifications.Jobs, matchers.ArgumentCaptor[libjobs.Job]) {
	t.Helper()
	jobs := mock.Mock[certifications.Jobs](mock.NewMockController(t))
	inserted := mock.Captor[libjobs.Job]()
	_ = mock.When(jobs.Enqueue(mock.AnyContext(), inserted.Capture())).ThenReturn(nil)
	return jobs, inserted
}

// newOps builds a certifications Operations for the emit path: mocked
// programs/editions/event repos (authz), the given jobs seam, and nil for
// everything the emit path never touches (events, certs, email).
func newOps(
	programs ports.ProgramRepo,
	editions ports.EditionRepo,
	authzEvents ports.EventRepo,
	enq certifications.Jobs,
) *certifications.Operations {
	return certifications.New(certifications.Deps{
		Editions: editions,
		Programs: programs,
		Jobs:     enq,
		Authz:    authz.New(authzEvents),
	})
}
