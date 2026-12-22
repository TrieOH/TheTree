package app

import (
	"context"
	"fmt"
	"time"

	"IdentityX/internal/features/crypto_keys"
	"IdentityX/internal/features/profile_schemas"
	"IdentityX/internal/features/profiles"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/keys"
	"IdentityX/internal/setup"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/telemetry"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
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

// loadStartup asks the database for everything at once. The container can run
// far from it, and every cold start waits for this, so what costs is the
// number of round trips: a batch is two (prepare, then run), where one query
// after another was two each. Postgres runs a batch as one transaction.
func loadStartup(ctx context.Context, db *pgxpool.Pool, repos startupRepos, sweepBefore time.Time) (*startup, error) {
	ctx, span := telemetry.StartSpan(ctx, "boot.load")
	defer span.End()

	var out startup
	b := &pgx.Batch{}
	repos.projects.QueueListAll(b, &out.keys.Projects)
	repos.keys.QueueListActive(b, &out.keys.Active)
	repos.keys.QueueSweepAllRetiring(b, sweepBefore, &out.keys.Swept)
	repos.schemas.QueueUpsert(b, profiles.OrganizationSchema(), &out.orgSchema)
	repos.profiles.QueueListOrgProfilesBehind(b, &out.orgProfilesBehind)
	b.Queue(sqlc.HasAnyActor).QueryRow(func(row pgx.Row) error { return row.Scan(&out.setupDone) })
	err := db.SendBatch(ctx, b).Close()
	if err != nil {
		return nil, fmt.Errorf("load startup data: %w", err)
	}
	return &out, nil
}
