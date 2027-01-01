package app

import (
	spec "Informd"
	"Informd/gen/problems"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/backend/email"
	"github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/backend/jobs"
	"github.com/TrieOH/ts/kit/backend/postgres"
)

// New is the whole of Informd. main.go runs it and the tests open it, so what
// the tests see is what runs in production. The tests give it their own queue.
func New(cfg Config, queue ...jobs.Option) backend.App {
	return backend.App{
		Name:   cfg.AppName,
		Spec:   spec.OpenAPISpec,
		Server: cfg.Server,
		CORS:   cfg.CORS,
		Modules: []backend.Module{
			postgres.Module(cfg.Postgres, problems.Constraints(), postgres.SkipPing()),
			identityx.Module(cfg.IdentityX),
			email.Module(cfg.SMTP),
			jobs.Module(cfg.Jobs, queue...),
		},
		Build:      Build(cfg),
		Errors:     problems.Mapper(nil),
		Problems:   problems.Docs,
		Operations: problems.Operations,
	}
}
