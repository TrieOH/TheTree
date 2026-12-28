package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"IdentityX/gen/db"
	"IdentityX/internal/features/audit_log"
	"IdentityX/internal/features/authn"
	"IdentityX/internal/features/keys"
	"IdentityX/internal/features/profiles"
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
	keys                   keys.Loaded
	schemasBefore          []models.ProjectProfileSchema // the next two, before this boot wrote them
	orgSchema              models.ProjectProfileSchema
	orgProfilesBehind      []models.OrganizationProfile
	platformSchema         models.ProjectProfileSchema
	platformProfilesBehind []models.ActorProfile
	setupDone              bool
}

// setupState starts from what the batch found, so the first request of a
// platform that is set up doesn't ask again.
func (s *startup) setupState(probe func(context.Context) (bool, error)) *authn.State {
	st := authn.NewState(probe)
	if s.setupDone {
		st.MarkComplete()
	}
	return st
}

// apply does what the batch found to do: it records the embedded schemas this
// boot changed, moves the profiles behind them, and publishes the platform's
// legal documents that left draft.
func (s *startup) apply(ctx context.Context, log *audit_log.Log, f *Features) error {
	s.recordSchemas(audit_log.AsSystem(ctx), log)
	err := f.Profiles.MigrateOrgProfiles(ctx, &s.orgSchema, s.orgProfilesBehind)
	if err != nil {
		return err
	}
	err = f.Profiles.MigratePlatformProfiles(ctx, &s.platformSchema, s.platformProfilesBehind)
	if err != nil {
		return err
	}
	return f.LegalDocuments.SyncPlatformDocuments(audit_log.AsSystem(ctx))
}

// recordSchemas records the embedded schemas this boot changed, if any.
func (s *startup) recordSchemas(ctx context.Context, log *audit_log.Log) {
	for _, saved := range []*models.ProjectProfileSchema{&s.orgSchema, &s.platformSchema} {
		var old *models.ProjectProfileSchema
		for i := range s.schemasBefore {
			if s.schemasBefore[i].Scope == saved.Scope {
				old = &s.schemasBefore[i]
			}
		}
		audit_log.ProfileSchemaSet(ctx, log, old, saved)
	}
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
func loadStartup(ctx context.Context, pool *pgxpool.Pool, sweepBefore time.Time) (*startup, error) {
	ctx, span := telemetry.StartSpan(ctx, "boot.load")
	defer span.End()

	for attempt := 1; ; attempt++ {
		out, err := loadOnce(ctx, pool, sweepBefore)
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

func loadOnce(ctx context.Context, pool *pgxpool.Pool, sweepBefore time.Time) (*startup, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	var out startup
	queries, b := db.NewDB(pool), &pgx.Batch{}
	queries.QueueListProjects(b, &out.keys.Projects)
	queries.QueueListActiveCryptoKeys(b, &out.keys.Active)
	queries.QueueSweepAllRetiringCryptoKeys(b, &sweepBefore, &out.keys.Swept)
	queries.QueueListPlatformProfileSchemas(b, &out.schemasBefore)
	queries.QueueUpsertProfileSchema(b, profiles.OrganizationSchema(), &out.orgSchema)
	queries.QueueListOrgProfilesBehindActive(b, &out.orgProfilesBehind)
	queries.QueueUpsertProfileSchema(b, profiles.PlatformSchema(), &out.platformSchema)
	queries.QueueListPlatformActorProfilesBehindActive(b, &out.platformProfilesBehind)
	queries.QueueHasAnyActor(b, &out.setupDone)
	err := database.BatchOnce(ctx, pool, b)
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
