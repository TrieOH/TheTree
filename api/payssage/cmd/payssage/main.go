package main

import (
	spec "payssage"
	"payssage/internal/app"
	"payssage/internal/app/errmap"
	"payssage/internal/config"
	"payssage/internal/problems"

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
			// The boot asks the database nothing, so it only has to connect.
			postgres.Module(cfg.Postgres, problems.Constraints(), postgres.SkipPing()),
			identityx.Module(cfg.IdentityX, identityx.AcceptAPIKeys()),
			jobs.Module(cfg.Jobs),
			email.Module(cfg.SMTP),
		},
		Build:    app.Build(cfg),
		Errors:   problems.Mapper(errmap.Problem),
		Problems: problems.Docs,
		// Generated, so a boot doesn't parse the spec.
		Operations: problems.Operations,
	}), "payssage exited with error")
}
