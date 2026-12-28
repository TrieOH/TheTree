package testsetup

import (
	"context"
	"encoding/json"

	"github.com/TrieOH/ts/kit/jobs"
)

// reporter is a testing.TB or a *rapid.T.
type reporter interface {
	Helper()
	Fatalf(format string, args ...any)
}

// Args are what the jobs of one name were queued with, in order.
func Args[T any](tb reporter, queued []jobs.Job, name string) []T {
	tb.Helper()
	var out []T
	for _, job := range queued {
		if job.Kind() != name {
			continue
		}
		var arg T
		err := json.Unmarshal(encode(tb, job).Args, &arg)
		if err != nil {
			tb.Fatalf("%s: %v", name, err)
		}
		out = append(out, arg)
	}
	return out
}

// Run runs the job of that name, one of those from declares, as the queue
// does. arg is nil for one that takes nothing.
func Run(tb reporter, from jobs.Lister, name string, arg any) error {
	tb.Helper()
	registry, err := jobs.Collect([]jobs.Lister{from})
	if err != nil {
		tb.Fatalf("%v", err)
	}
	return registry.Dispatch(context.Background(), encode(tb, jobs.New(name, arg)))
}

func encode(tb reporter, job jobs.Job) jobs.Envelope {
	tb.Helper()
	env, err := jobs.Encode(context.Background(), job)
	if err != nil {
		tb.Fatalf("encode %s: %v", job.Kind(), err)
	}
	return env
}
