package main

import (
	spec "univents"
	"univents/internal/app"
	"univents/internal/config"
	"univents/internal/problems"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/backend/email"
	"github.com/TrieOH/ts/kit/backend/identityx"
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
			postgres.Module(cfg.Postgres, problems.Constraints()),
			identityx.Module(cfg.IdentityX, identityx.RequireVerifiedEmail(cfg.RequireVerifiedEmail)),
			email.Module(cfg.SMTP),
			jobs.Module(cfg.Jobs),
		},
		Build:    app.Build(cfg),
		Errors:   problems.Mapper(nil),
		Problems: problems.Docs,
	}), "univents exited with error")
}
