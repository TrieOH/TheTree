package main

import (
	spec "IdentityX"
	"IdentityX/internal/app"
	"IdentityX/internal/app/errmap"
	"IdentityX/internal/config"
	"IdentityX/internal/problems"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/backend/email"
	"github.com/TrieOH/ts/kit/backend/jobs"
	"github.com/TrieOH/ts/kit/backend/postgres"
	libconfig "github.com/TrieOH/ts/kit/config"
	"github.com/TrieOH/ts/kit/errx"
)

func main() {
	cfg := libconfig.Load[config.Config]()
	errx.Exit(backend.Run(backend.App{
		Name:   cfg.AppName,
		Spec:   spec.OpenAPISpec,
		Server: cfg.Server,
		CORS:   cfg.CORS,
		Modules: []backend.Module{
			// Build starts with app.loadStartup, which asks and retries.
			postgres.Module(cfg.Postgres, problems.Constraints(), postgres.SkipPing()),
			email.Module(cfg.SMTP),
			jobs.Module(cfg.Jobs),
		},
		Build:    app.Build(cfg),
		Errors:   problems.Mapper(errmap.Problem),
		Problems: problems.Docs,
		// Generated, so a boot doesn't parse the 500 KB spec.
		Operations: problems.Operations,
	}), "identityx exited with error")
}
