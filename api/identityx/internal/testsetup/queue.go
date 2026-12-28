package testsetup

import (
	"sync"
	"testing"
	"time"

	"github.com/TrieOH/ts/kit/jobs"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

// Queue is a mock job queue that keeps what is put in it.
type Queue struct {
	jobs.DelayedEnqueuer

	mu   sync.Mutex
	kept []jobs.Job
}

func newQueue(tb testing.TB) *Queue {
	tb.Helper()
	q := &Queue{DelayedEnqueuer: mock.Mock[jobs.DelayedEnqueuer](mock.NewMockController(tb))}
	keep := func(args []any) []any {
		q.mu.Lock()
		defer q.mu.Unlock()
		q.kept = append(q.kept, args[1].(jobs.Job))
		return []any{nil}
	}
	_ = mock.When(q.Enqueue(mock.AnyContext(), mock.Any[jobs.Job]())).ThenAnswer(keep)
	_ = mock.When(q.EnqueueAfter(mock.AnyContext(), mock.Any[jobs.Job](), mock.Any[time.Duration]())).ThenAnswer(keep)
	return q
}

// Take gives the jobs queued since the last Take.
func (q *Queue) Take() []jobs.Job {
	q.mu.Lock()
	defer q.mu.Unlock()
	taken := q.kept
	q.kept = nil
	return taken
}
