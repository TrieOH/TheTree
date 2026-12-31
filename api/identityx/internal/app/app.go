package app

import (
	spec "IdentityX"
	"IdentityX/gen/problems"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/backend/email"
	"github.com/TrieOH/ts/kit/backend/jobs"
	"github.com/TrieOH/ts/kit/backend/postgres"
)

// New is the whole of IdentityX. main.go runs it and the tests open it, so what
// the tests see is what runs in production. The tests give it their own queue.
func New(cfg Config, queue ...jobs.Option) backend.App {
	return backend.App{
		Name:   cfg.AppName,
		Spec:   spec.OpenAPISpec,
		Server: cfg.Server,
		CORS:   cfg.CORS,
		Modules: []backend.Module{
			// Build starts with loadStartup, which asks and retries.
			postgres.Module(cfg.Postgres, problems.Constraints(), postgres.SkipPing()),
			email.Module(cfg.SMTP),
			jobs.Module(cfg.Jobs, queue...),
		},
		Build:    Build(cfg),
		Errors:   problems.Mapper(Problem),
		Problems: problems.Docs,
		// Generated, so a boot doesn't parse the 500 KB spec.
		Operations: problems.Operations,
	}
}
