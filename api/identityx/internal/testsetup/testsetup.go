// Package testsetup is for tests only: a real database, and the rows tests
// start from. Nothing outside tests imports it.
package testsetup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/gen/db"
	queued "IdentityX/gen/jobs"
	"IdentityX/gen/problems"
	"IdentityX/internal/features/audit_log"
	"IdentityX/internal/rules/authz"
	"IdentityX/models"
	"lib/apikeys"
	"lib/crypto"
	"lib/testing/pgtest"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/jobs/jobstest"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

// World is one test's database and what is in it.
type World struct {
	tb    testing.TB
	Pool  *pgxpool.Pool
	DB    *db.DB
	Authz *authz.Service
	Audit *audit_log.Log
	// Jobs is a job queue: it keeps what is put in it, and runs nothing.
	Jobs *jobstest.Queue
	// Queue puts jobs in Jobs, as the features do.
	Queue *queued.Queue
	// NoQueue is a job queue that refuses every job. An audit entry has to be
	// written directly, or the test fails to find it.
	NoQueue *queued.Queue
	// Database is the one Pool is on.
	Database *pgtest.Database
}

// New is a world on a migrated Postgres, only for the test. It skips the test in
// -short mode.
func New(tb testing.TB) *World {
	tb.Helper()
	database.UseConstraints(problems.Constraints())
	pg := Postgres(tb)
	return on(tb, pg, pg.Pool)
}

// Broken is a world whose every query fails with err.
func Broken(tb testing.TB, err error) *World {
	tb.Helper()
	return on(tb, nil, pgtest.Broken(tb, err))
}

// At is a world where it is the time the clock was last set to, in the
// database too.
func At(tb testing.TB, start time.Time) (*World, *Clock) {
	tb.Helper()
	w := New(tb)
	clock := &Clock{tb: tb, database: w.Database}
	clock.Set(start)
	return w, clock
}

// Clock is the time in a database.
type Clock struct {
	tb       testing.TB
	database *pgtest.Database
}

// Set makes it that time.
func (c *Clock) Set(now time.Time) {
	c.tb.Helper()
	c.database.SetTime(c.tb, now)
}

// Hook is the same world, but before is called with the SQL of each query
// about to run, and fails it with the error it gives.
func (w *World) Hook(before func(sql string) error) *World {
	w.tb.Helper()
	return on(w.tb, w.Database, w.Database.Hook(w.tb, before))
}

// IsQuery reports whether sql is the query of a name in db/queries.
func IsQuery(sql, name string) bool { return strings.HasPrefix(sql, "-- name: "+name+" ") }

func on(tb testing.TB, pg *pgtest.Database, pool *pgxpool.Pool) *World {
	tb.Helper()
	queries := db.NewDB(pool)
	refuses, kept := noQueue(tb), jobstest.New()
	return &World{
		tb: tb, Database: pg, Pool: pool, DB: queries, Authz: authz.New(queries), Audit: audit_log.NewLog(queries, refuses),
		Jobs: kept, Queue: queued.NewQueue(kept), NoQueue: queued.NewQueue(refuses),
	}
}

// RunJob runs the job of that name, one of those from declares. arg is nil for
// one that takes nothing.
func RunJob(from jobs.Lister, name string, arg any) error {
	registry, err := jobs.Collect([]jobs.Lister{from})
	if err != nil {
		return err
	}
	job, err := jobs.Encode(context.Background(), jobs.New(name, arg))
	if err != nil {
		return err
	}
	return registry.Dispatch(context.Background(), job)
}

func noQueue(tb testing.TB) jobs.DelayedEnqueuer { //nolint:ireturn // a mock
	tb.Helper()
	q := mock.Mock[jobs.DelayedEnqueuer](mock.NewMockController(tb))
	refused := errors.New("testsetup: no job queue")
	_ = mock.When(q.Enqueue(mock.AnyContext(), mock.Any[jobs.Job]())).ThenReturn(refused)
	_ = mock.When(q.EnqueueAfter(mock.AnyContext(), mock.Any[jobs.Job](), mock.Any[time.Duration]())).ThenReturn(refused)
	return q
}

// Postgres is a migrated database, only for the test.
func Postgres(tb testing.TB) *pgtest.Database {
	tb.Helper()
	_, file, _, _ := runtime.Caller(0) //nolint:dogsled // only the file matters
	return pgtest.Start(tb).Migrated(tb, filepath.Join(filepath.Dir(file), "../../db/migrations"))
}

// Actor registers a human who signs in with a password. Each edit changes
// what is registered.
func (w *World) Actor(email string, edits ...func(*db.RegisterActorParams)) *models.Actor {
	w.tb.Helper()
	in := db.RegisterActorParams{AuthMethod: models.PasswordAuthMethod, Email: &email, Type: models.HumanActorType}
	for _, edit := range edits {
		edit(&in)
	}
	return must(w.DB.RegisterActor(context.Background(), in))(w.tb, "register "+email)
}

// InProject puts an actor in a project's own user base.
func InProject(id uuid.UUID) func(*db.RegisterActorParams) {
	return func(in *db.RegisterActorParams) { in.ProjectID = &id }
}

// WithHash gives an actor a password hash.
func WithHash(hash string) func(*db.RegisterActorParams) {
	return func(in *db.RegisterActorParams) { in.PasswordHash = &hash }
}

// Verified gives an actor a proven email.
func Verified(in *db.RegisterActorParams) { in.VerifiedAt = new(time.Now()) }

// OfType makes an actor something other than a human.
func OfType(typ models.ActorType) func(*db.RegisterActorParams) {
	return func(in *db.RegisterActorParams) { in.Type = typ }
}

// Org creates an organization owned by owner, who is a member of it.
func (w *World) Org(owner *models.Actor, slug string) *models.Organization {
	w.tb.Helper()
	org := must(w.DB.CreateOrganization(context.Background(), db.CreateOrganizationParams{
		OwnerID: &owner.ID, Name: slug, Slug: slug, Visibility: models.ProfileVisibilityPublic,
	}))(w.tb, "create organization "+slug)
	w.OrgMember(org, owner, models.OrganizationRoleOwner)
	return org
}

// APIKey stores a key that generated is the secret of, in its subject's
// project. Each edit changes what is stored.
func (w *World) APIKey(subject *models.Actor, generated *apikeys.GeneratedAPIKey, edits ...func(*db.CreateApiKeyParams)) *models.APIKey {
	w.tb.Helper()
	in := db.CreateApiKeyParams{
		SubjectID: subject.ID, ProjectID: subject.ProjectID, Name: "key", DisplayPrefix: generated.DisplayPrefix, KeyHash: generated.Hash, CreatedBy: &subject.ID,
	}
	for _, edit := range edits {
		edit(&in)
	}
	return must(w.DB.CreateApiKey(context.Background(), in))(w.tb, "create api key")
}

// EncryptionKey is ENCRYPTION_KEY in tests.
var EncryptionKey = strings.Repeat("ab", 32)

// Hasher hashes with the same key.
var Hasher = func() *crypto.Hasher {
	h, err := crypto.NewHasher(EncryptionKey, models.PersonHashLabel)
	if err != nil {
		panic(err)
	}
	return h
}()

// Vault seals and opens test keys with a fixed master key.
var Vault = func() *crypto.Vault {
	v, err := crypto.NewVault(EncryptionKey)
	if err != nil {
		panic(err)
	}
	return v
}()

// SigningKey gives a project, or the platform when it's nil, a key to sign
// tokens with.
func (w *World) SigningKey(projectID *uuid.UUID) *models.CryptoKey {
	w.tb.Helper()
	pair := must(Vault.GenerateKeyPair(string(models.SigningCryptoKeyType)))(w.tb, "generate key pair")
	return must(w.DB.CreateCryptoKey(context.Background(), db.CreateCryptoKeyParams{
		ProjectID: projectID, Type: models.SigningCryptoKeyType, PublicKey: pair.Public, EncryptedPrivateKey: pair.EncryptedPrivate,
		Algorithm: pair.Algorithm, ExpiresAt: new(time.Now().Add(168 * time.Hour)),
	}))(w.tb, "create signing key")
}

// OrgMember adds actor to org.
func (w *World) OrgMember(org *models.Organization, actor *models.Actor, role models.OrganizationRole) {
	w.tb.Helper()
	w.ok(w.DB.AddOrganizationMember(context.Background(), db.AddOrganizationMemberParams{
		OrganizationID: org.ID, ActorID: actor.ID, Role: role,
	}), "add organization member")
}

// Project creates a project owned by owner, or by org when there is one.
func (w *World) Project(owner *models.Actor, org *models.Organization, slug string) *models.Project {
	w.tb.Helper()
	in := db.CreateProjectParams{OwnerID: &owner.ID, BrandSlug: slug, Name: slug, Metadata: json.RawMessage(`{}`)}
	if org != nil {
		in.OrganizationID = &org.ID
	}
	return must(w.DB.CreateProject(context.Background(), in))(w.tb, "create project "+slug)
}

// AProject is a project whose owner the test has no use for.
func (w *World) AProject(slug string) *models.Project {
	w.tb.Helper()
	return w.Project(w.Actor(slug+"-owner@trieoh.com"), nil, slug)
}

// ProjectMember adds actor to project.
func (w *World) ProjectMember(project *models.Project, actor *models.Actor, role models.ProjectRole) {
	w.tb.Helper()
	w.ok(w.DB.AddProjectMember(context.Background(), db.AddProjectMemberParams{
		ProjectID: project.ID, ActorID: actor.ID, Role: role, Metadata: json.RawMessage(`{}`),
	}), "add project member")
}

// PlatformRole gives actor a role on the platform.
func (w *World) PlatformRole(actor *models.Actor, role models.PlatformRole) {
	w.tb.Helper()
	must(w.DB.GivePlatformRole(context.Background(), db.GivePlatformRoleParams{ActorID: actor.ID, Role: role}))(w.tb, "give platform role")
}

// Reload is actor as the database has it now.
func (w *World) Reload(actor *models.Actor) *models.Actor {
	w.tb.Helper()
	return must(w.DB.GetActorByID(context.Background(), actor.ID))(w.tb, "reload actor")
}

// Exec runs sql, for the states no query of the service makes.
func (w *World) Exec(sql string, args ...any) {
	w.tb.Helper()
	_, err := w.Pool.Exec(context.Background(), sql, args...)
	w.ok(err, sql)
}

// Read is the one value sql gives.
func Read[T any](w *World, sql string, args ...any) T { //nolint:ireturn // T is the caller's
	w.tb.Helper()
	rows, err := w.Pool.Query(context.Background(), sql, args...)
	w.ok(err, sql)
	return must(pgx.CollectExactlyOneRow(rows, pgx.RowTo[T]))(w.tb, sql)
}

func (w *World) ok(err error, doing string) {
	w.tb.Helper()
	if err != nil {
		w.tb.Fatalf("testsetup: %s: %v", doing, err)
	}
}

func must[T any](v T, err error) func(testing.TB, string) T {
	return func(tb testing.TB, doing string) T {
		tb.Helper()
		if err != nil {
			tb.Fatal(fmt.Errorf("testsetup: %s: %w", doing, err))
		}
		return v
	}
}

// As is a context signed in as actor, with a token.
func As(actor *models.Actor) context.Context {
	return models.WithIdentity(context.Background(), &models.Identity{
		Sub:         models.Subject{ID: actor.ID, ProjectID: actor.ProjectID, Email: actor.Email, Type: actor.Type, VerifiedAt: actor.VerifiedAt},
		HasPassword: actor.PasswordHash != nil,
		Cred:        models.Credential{Type: models.TokenCredentialType},
	})
}

// Caller is who ctx is signed in as, for calling an operation directly. The
// handler gets it the same way, and refuses a request without one.
func Caller(ctx context.Context) *models.Identity {
	caller, err := models.RequireIdentity(ctx)
	if err != nil {
		panic(err)
	}
	return caller
}
