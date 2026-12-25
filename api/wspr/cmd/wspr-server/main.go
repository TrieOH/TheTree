package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	spec "wspr"
	"wspr/db"
	"wspr/internal/app"
	"wspr/internal/config"
	"wspr/internal/problems"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/backend/postgres"
	libconfig "github.com/TrieOH/ts/kit/config"
	"github.com/TrieOH/ts/kit/errx"
)

func main() {
	err := setDefaults()
	if err != nil {
		fmt.Fprintln(os.Stderr, "wspr-server:", err)
		os.Exit(1)
	}
	if len(os.Args) > 1 {
		err = run(context.Background(), os.Args[1:])
		if errors.Is(err, errCancelled) {
			os.Exit(130)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "wspr-server:", err)
			os.Exit(1)
		}
		return
	}
	cfg := libconfig.Load[config.Config]()
	errx.Exit(backend.Run(backend.App{
		Name:   cfg.AppName,
		Spec:   spec.OpenAPISpec,
		Server: cfg.Server,
		CORS:   cfg.CORS,
		Modules: []backend.Module{
			postgres.Module(cfg.Postgres, problems.Constraints(), postgres.Migrations("wspr", db.Migrations)),
		},
		Build:      app.Build(cfg),
		Errors:     problems.Mapper(nil),
		Problems:   problems.Docs,
		Operations: problems.Operations,
	}), "wspr-server exited with error")
}

func run(ctx context.Context, args []string) error {
	switch {
	case args[0] == "admin":
		return runAdmin(ctx, args[1:])
	case args[0] == "migrate" && len(args) == 1:
		return runMigrate(ctx)
	}
	return errors.New("with no arguments it runs the API\n" + usage)
}
