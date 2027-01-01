package app

import (
	spec "wspr"
	"wspr/db"
	"wspr/gen/problems"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/backend/postgres"
)

// New is the whole of WSPR. main.go runs it and the tests open it, so what the
// tests see is what runs in production.
func New(cfg Config) backend.App {
	return backend.App{
		Name:   cfg.AppName,
		Spec:   spec.OpenAPISpec,
		Server: cfg.Server,
		CORS:   cfg.CORS,
		Modules: []backend.Module{
			postgres.Module(cfg.Postgres, problems.Constraints(), postgres.Migrations("wspr", db.Migrations)),
		},
		Build:      Build(cfg),
		Errors:     problems.Mapper(nil),
		Problems:   problems.Docs,
		Operations: problems.Operations,
	}
}
