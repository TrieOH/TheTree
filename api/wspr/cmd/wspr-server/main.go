package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	spec "wspr"
	"wspr/db"
	"wspr/internal/app"
	"wspr/internal/config"
	"wspr/internal/problems"
	"wspr/internal/sqlc"
	"wspr/internal/wsprcrypto"

	libcrypto "lib/crypto"
	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/backend/postgres"
	libconfig "github.com/TrieOH/ts/kit/config"
	"github.com/TrieOH/ts/kit/errx"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "admin" {
		if err := runAdmin(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "wspr-server admin: %v\n", err)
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
		Build:    app.Build(cfg),
		Errors:   problems.Mapper(nil),
		Problems: problems.Docs,
	}), "wspr-server exited with error")
}

func runAdmin(args []string) error {
	if len(args) == 0 || args[0] != "create" {
		return fmt.Errorf("usage: wspr-server admin create --email <email> --password <password>")
	}
	fs := flag.NewFlagSet("admin create", flag.ContinueOnError)
	email := fs.String("email", "", "admin email")
	password := fs.String("password", "", "admin password")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *email == "" || *password == "" {
		return fmt.Errorf("--email and --password are required")
	}

	cfg := libconfig.Load[config.Config]()
	// Verify root key is present and valid as required by design ("database access and the root key").
	if _, err := wsprcrypto.ParseRootKey(cfg.RootKey); err != nil {
		return err
	}

	ctx := context.Background()
	dsn := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s",
		cfg.Postgres.User, cfg.Postgres.Password, cfg.Postgres.Host, cfg.Postgres.Port, cfg.Postgres.DB, cfg.Postgres.SSLMode)
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connect db: %w", err)
	}
	defer pool.Close()

	hash, err := libcrypto.Hash(*password, libcrypto.Default)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}

	adm, err := sqlc.New(pool).CreateAdmin(ctx, sqlc.CreateAdminParams{
		Email:        *email,
		PasswordHash: hash,
	})
	if err != nil {
		return fmt.Errorf("create admin: %w", err)
	}
	fmt.Printf("created admin %s (%s)\n", adm.Email, adm.ID)
	return nil
}
