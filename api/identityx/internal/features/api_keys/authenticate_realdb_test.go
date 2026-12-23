package api_keys_test

import (
	"context"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"IdentityX/internal/authz"
	"IdentityX/internal/features/actors"
	"IdentityX/internal/features/api_keys"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/platform_roles"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"lib/apikeys"

	"github.com/TrieOH/ts/kit/testdb"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type apiKeyQueryCounter struct {
	count atomic.Int64
}

func (q *apiKeyQueryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	q.count.Add(1)
	return ctx
}

func (q *apiKeyQueryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func newRealDBAuthEnv(tb testing.TB) (*api_keys.Operations, string, *apiKeyQueryCounter) {
	tb.Helper()
	basePool := testdb.Postgres(tb, "../../../db/migrations")

	counter := &apiKeyQueryCounter{}
	cfg := basePool.Config().Copy()
	cfg.ConnConfig.Tracer = counter
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		tb.Fatalf("pgxpool.NewWithConfig: %v", err)
	}
	tb.Cleanup(pool.Close)

	ctx := context.Background()
	q := sqlc.New(pool)

	actorsRepo := actors.NewRepo(q)
	apiKeysRepo := api_keys.NewRepo(q)
	projectsRepo := projects.NewRepo(q)
	orgsRepo := organizations.NewRepo(q)
	rolesRepo := platform_roles.NewRepo(q)

	email := new("svc@acme.test")
	actor, err := actorsRepo.Register(ctx, models.Actor{
		Email:        email,
		AuthMethod:   models.PasswordAuthMethod,
		PasswordHash: new("hash"),
		Type:         models.HumanActorType,
	})
	if err != nil {
		tb.Fatalf("actorsRepo.Register: %v", err)
	}

	secret := []byte("benchmark-hmac-secret-32-bytes!!")
	gen, err := apikeys.GenerateAPIKey("acme", "prod", secret)
	if err != nil {
		tb.Fatalf("GenerateAPIKey: %v", err)
	}

	_, err = apiKeysRepo.Create(ctx, models.APIKey{
		SubjectID:     actor.ID,
		Name:          "bench-key",
		DisplayPrefix: gen.DisplayPrefix,
		KeyHash:       gen.Hash,
		CreatedBy:     actor.ID,
	})
	if err != nil {
		tb.Fatalf("apiKeysRepo.Create: %v", err)
	}

	ops := api_keys.New(api_keys.Deps{
		HmacSecret: secret,
		Actors:     actorsRepo,
		APIKeys:    apiKeysRepo,
		Projects:   projectsRepo,
		Authz:      authz.New(orgsRepo, projectsRepo, rolesRepo),
	})

	return ops, gen.Raw, counter
}

func TestMeasureAPIKeyAuthenticateRealDB(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real DB perf measurement in -short mode")
	}

	ops, rawKey, counter := newRealDBAuthEnv(t)
	ctx := context.Background()

	for range 10 {
		_, err := ops.Authenticate(ctx, rawKey)
		if err != nil {
			t.Fatalf("warmup Authenticate: %v", err)
		}
	}

	const n = 500
	counter.count.Store(0)
	durs := make([]time.Duration, n)
	startAll := time.Now()
	for i := range n {
		t0 := time.Now()
		ident, err := ops.Authenticate(ctx, rawKey)
		if err != nil {
			t.Fatalf("Authenticate iter %d: %v", i, err)
		}
		if ident.Sub.ID == uuid.Nil() {
			t.Fatalf("empty subject id")
		}
		durs[i] = time.Since(t0)
	}
	total := time.Since(startAll)
	queries := counter.count.Load()

	slices.Sort(durs)
	fmt.Printf("APIKEY_AUTH | n=%d | queries/call=%.2f | avg=%v | p50=%v | p95=%v | p99=%v | ops/s=%.1f\n",
		n, float64(queries)/float64(n), total/time.Duration(n), durs[n/2], durs[n*95/100], durs[n*99/100], float64(n)/total.Seconds())
	if queries != 0 {
		t.Fatalf("expected 0 SQL queries on warm cache (%d calls), got %d", n, queries)
	}
}

func TestAPIKeyCacheInvalidatedOnRevokeRealDB(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real DB cache invalidation test in -short mode")
	}

	basePool := testdb.Postgres(t, "../../../db/migrations")
	ctx := context.Background()
	q := sqlc.New(basePool)

	actorsRepo := actors.NewRepo(q)
	apiKeysRepo := api_keys.NewRepo(q)
	projectsRepo := projects.NewRepo(q)
	orgsRepo := organizations.NewRepo(q)
	rolesRepo := platform_roles.NewRepo(q)

	email := new("revoke-cache@acme.test")
	actor, err := actorsRepo.Register(ctx, models.Actor{
		Email:        email,
		AuthMethod:   models.PasswordAuthMethod,
		PasswordHash: new("hash"),
		Type:         models.HumanActorType,
	})
	if err != nil {
		t.Fatalf("actorsRepo.Register: %v", err)
	}
	proj, err := projectsRepo.Create(ctx, models.Project{
		OwnerID:   actor.ID,
		Name:      "Cache Project",
		BrandSlug: "cacheproj",
		Metadata:  []byte(`{}`),
	})
	if err != nil {
		t.Fatalf("projectsRepo.Create: %v", err)
	}

	secret := []byte("benchmark-hmac-secret-32-bytes!!")
	gen, err := apikeys.GenerateAPIKey("cacheproj", "prod", secret)
	if err != nil {
		t.Fatalf("GenerateAPIKey: %v", err)
	}
	created, err := apiKeysRepo.Create(ctx, models.APIKey{
		SubjectID:     actor.ID,
		ProjectID:     &proj.ID,
		Name:          "revokable-key",
		DisplayPrefix: gen.DisplayPrefix,
		KeyHash:       gen.Hash,
		CreatedBy:     actor.ID,
	})
	if err != nil {
		t.Fatalf("apiKeysRepo.Create: %v", err)
	}

	ops := api_keys.New(api_keys.Deps{
		HmacSecret: secret,
		Actors:     actorsRepo,
		APIKeys:    apiKeysRepo,
		Projects:   projectsRepo,
		Authz:      authz.New(orgsRepo, projectsRepo, rolesRepo),
	})

	_, err = ops.Authenticate(ctx, gen.Raw)
	if err != nil {
		t.Fatalf("initial Authenticate: %v", err)
	}

	_, err = apiKeysRepo.RevokeByProject(ctx, proj.ID, created.ID)
	if err != nil {
		t.Fatalf("RevokeByProject: %v", err)
	}
	_, err = ops.Authenticate(ctx, gen.Raw)
	if err == nil {
		t.Fatalf("expected Authenticate to fail immediately after RevokeByProject")
	}
}

func BenchmarkAPIKeyAuthenticateRealDB(b *testing.B) {
	ops, rawKey, _ := newRealDBAuthEnv(b)
	ctx := context.Background()

	_, err := ops.Authenticate(ctx, rawKey)
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_, err := ops.Authenticate(ctx, rawKey)
		if err != nil {
			b.Fatal(err)
		}
	}
}
