package main

import (
	spec "Informd"
	"Informd/internal/app"
	"Informd/internal/config"
	"Informd/internal/problems"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/backend/identityx"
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
			postgres.Module(cfg.Postgres, problems.Constraints(), postgres.SkipPing()),
			identityx.Module(cfg.IdentityX),
		},
		Build:      app.Build(cfg),
		Errors:     problems.Mapper(nil),
		Problems:   problems.Docs,
		Operations: problems.Operations,
	}), "informd exited with error")
}
