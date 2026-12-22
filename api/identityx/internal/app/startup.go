package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"IdentityX/internal/features/crypto_keys"
	"IdentityX/internal/features/profile_schemas"
	"IdentityX/internal/features/profiles"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/keys"
	"IdentityX/internal/setup"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/telemetry"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/codes"
)

// startup is what Build needs from the database before it can serve.
type startup struct {
	keys              keys.Loaded
	orgSchema         models.ProjectProfileSchema
	orgProfilesBehind []models.OrganizationProfile
	setupDone         bool
}

// setupState starts from what the batch found, so the first request of a
// platform that is set up doesn't ask again.
func (s *startup) setupState(probe func(context.Context) (bool, error)) *setup.State {
	st := setup.NewState(probe)
	if s.setupDone {
		st.MarkComplete()
	}
	return st
}

type startupRepos struct {
	keys     *crypto_keys.Repo
	projects *projects.Repo
	schemas  *profile_schemas.Repo
	profiles *profiles.Repo
}

// The startup batch is the first thing the database is asked, so it is what
// finds a database that takes a connection but isn't ready yet.
const (
	loadAttempts   = 5
	loadRetryDelay = 2 * time.Second
)

// loadStartup asks the database for everything at once. The container can run
// far from it, and every cold start waits for this, so what costs is the
// number of round trips: this is one, where one query after another was two
// each. Postgres runs a batch as one transaction, so a failed one can be
// sent again.
func loadStartup(ctx context.Context, db *pgxpool.Pool, repos startupRepos, sweepBefore time.Time) (*startup, error) {
	ctx, span := telemetry.StartSpan(ctx, "boot.load")
	defer span.End()

	for attempt := 1; ; attempt++ {
		out, err := loadOnce(ctx, db, repos, sweepBefore)
		if err == nil {
			return out, nil
		}
		if attempt == loadAttempts || !databaseUnready(err) {
			span.RecordError(err)
			span.SetStatus(codes.Error, "load")
			return nil, fmt.Errorf("load startup data: %w", err)
		}
		telemetry.Log().WarnContext(ctx, "startup data not loaded, trying again", slog.Int("attempt", attempt), telemetry.Err(err))
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("load startup data: %w", ctx.Err())
		case <-time.After(loadRetryDelay):
		}
	}
}

func loadOnce(ctx context.Context, db *pgxpool.Pool, repos startupRepos, sweepBefore time.Time) (*startup, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	var out startup
	b := &pgx.Batch{}
	repos.projects.QueueListAll(b, &out.keys.Projects)
	repos.keys.QueueListActive(b, &out.keys.Active)
	repos.keys.QueueSweepAllRetiring(b, sweepBefore, &out.keys.Swept)
	repos.schemas.QueueUpsert(b, profiles.OrganizationSchema(), &out.orgSchema)
	repos.profiles.QueueListOrgProfilesBehind(b, &out.orgProfilesBehind)
	b.Queue(sqlc.HasAnyActor).QueryRow(func(row pgx.Row) error { return row.Scan(&out.setupDone) })
	err := database.BatchOnce(ctx, db, b)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// databaseUnready reports whether err is about reaching the database (the
// network, or Postgres's connection, resource and shutdown classes), not
// about what was asked. The second kind fails the same way every time.
func databaseUnready(err error) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	if !ok {
		var schema *database.SchemaError
		return !errors.As(err, &schema)
	}
	return slices.Contains([]string{"08", "53", "57"}, pgErr.Code[:min(2, len(pgErr.Code))])
}
