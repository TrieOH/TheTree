// Package testseed is for tests only: a real database, and the rows tests
// start from. Nothing outside tests imports it.
package testseed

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

	"IdentityX/internal/audit"
	"IdentityX/internal/authz"
	"IdentityX/internal/keyedhash"
	"IdentityX/internal/problems"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	"lib/apikeys"
	"lib/crypto"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/testdb"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

// World is one test's database and what is in it.
type World struct {
	tb    testing.TB
	Pool  *pgxpool.Pool
	DB    *sqlc.DB
	Authz *authz.Service
	Audit *audit.Log
	// Jobs is a job queue: it keeps what is put in it, and runs nothing.
	Jobs *Queue
	// NoQueue is a job queue that refuses every job. An audit entry has to be
	// written directly, or the test fails to find it.
	NoQueue jobs.DelayedEnqueuer
}

// New is a world on the package's migrated Postgres, empty again after the
// test. It skips the test in -short mode.
func New(tb testing.TB) *World {
	tb.Helper()
	database.UseConstraints(problems.Constraints())
	return On(tb, testdb.Postgres(tb, migrations()))
}

// Broken is a world whose every query fails with err.
func Broken(tb testing.TB, err error) *World {
	tb.Helper()
	return On(tb, testdb.Broken(tb, err))
}

// At is a world where it is the time the clock was last set to, in the
// database too.
func At(tb testing.TB, start time.Time) (*World, *testdb.Clock) {
	tb.Helper()
	clock := testdb.NewClock(tb, New(tb).Pool, start)
	return On(tb, clock.Pool), clock
}

// Hook is the same world, but before is called with the SQL of each query
// about to run, and fails it with the error it gives.
func (w *World) Hook(before func(sql string) error) *World {
	w.tb.Helper()
	return On(w.tb, testdb.Hook(w.tb, w.Pool, before))
}

// IsQuery reports whether sql is the query of a name in db/queries.
func IsQuery(sql, name string) bool { return strings.HasPrefix(sql, "-- name: "+name+" ") }

// On is a world on pool.
func On(tb testing.TB, pool *pgxpool.Pool) *World {
	tb.Helper()
	db := sqlc.NewDB(pool)
	refuses := noQueue(tb)
	return &World{tb: tb, Pool: pool, DB: db, Authz: authz.New(db), Audit: audit.New(db, refuses), Jobs: newQueue(tb), NoQueue: refuses}
}

func noQueue(tb testing.TB) jobs.DelayedEnqueuer { //nolint:ireturn // a mock
	tb.Helper()
	q := mock.Mock[jobs.DelayedEnqueuer](mock.NewMockController(tb))
	refused := errors.New("testseed: no job queue")
	_ = mock.When(q.Enqueue(mock.AnyContext(), mock.Any[jobs.Job]())).ThenReturn(refused)
	_ = mock.When(q.EnqueueAfter(mock.AnyContext(), mock.Any[jobs.Job](), mock.Any[time.Duration]())).ThenReturn(refused)
	return q
}

func migrations() string {
	_, file, _, _ := runtime.Caller(0) //nolint:dogsled // only the file matters
	return filepath.Join(filepath.Dir(file), "../../db/migrations")
}

// Actor registers a human who signs in with a password. Each edit changes
// what is registered.
func (w *World) Actor(email string, edits ...func(*sqlc.RegisterActorParams)) *models.Actor {
	w.tb.Helper()
	in := sqlc.RegisterActorParams{AuthMethod: models.PasswordAuthMethod, Email: &email, Type: models.HumanActorType}
	for _, edit := range edits {
		edit(&in)
	}
	return must(w.DB.RegisterActor(context.Background(), in))(w.tb, "register "+email)
}

// InProject puts an actor in a project's own user base.
func InProject(id uuid.UUID) func(*sqlc.RegisterActorParams) {
	return func(in *sqlc.RegisterActorParams) { in.ProjectID = &id }
}

// WithHash gives an actor a password hash.
func WithHash(hash string) func(*sqlc.RegisterActorParams) {
	return func(in *sqlc.RegisterActorParams) { in.PasswordHash = &hash }
}

// Verified gives an actor a proven email.
func Verified(in *sqlc.RegisterActorParams) { in.VerifiedAt = new(time.Now()) }

// OfType makes an actor something other than a human.
func OfType(typ models.ActorType) func(*sqlc.RegisterActorParams) {
	return func(in *sqlc.RegisterActorParams) { in.Type = typ }
}

// Org creates an organization owned by owner, who is a member of it.
func (w *World) Org(owner *models.Actor, slug string) *models.Organization {
	w.tb.Helper()
	org := must(w.DB.CreateOrganization(context.Background(), sqlc.CreateOrganizationParams{
		OwnerID: &owner.ID, Name: slug, Slug: slug, Visibility: models.ProfileVisibilityPublic,
	}))(w.tb, "create organization "+slug)
	w.OrgMember(org, owner, models.OrganizationRoleOwner)
	return org
}

// APIKey stores a key that generated is the secret of, in its subject's
// project. Each edit changes what is stored.
func (w *World) APIKey(subject *models.Actor, generated *apikeys.GeneratedAPIKey, edits ...func(*sqlc.CreateApiKeyParams)) *models.APIKey {
	w.tb.Helper()
	in := sqlc.CreateApiKeyParams{
		SubjectID: subject.ID, ProjectID: subject.ProjectID, Name: "key", DisplayPrefix: generated.DisplayPrefix, KeyHash: generated.Hash, CreatedBy: &subject.ID,
	}
	for _, edit := range edits {
		edit(&in)
	}
	return must(w.DB.CreateApiKey(context.Background(), in))(w.tb, "create api key")
}

// Hasher hashes with the same key.
var Hasher = func() *keyedhash.Hasher {
	h, err := keyedhash.New(strings.Repeat("ab", 32))
	if err != nil {
		panic(err)
	}
	return h
}()

// Vault seals and opens test keys with a fixed master key.
var Vault = func() *crypto.Vault {
	v, err := crypto.NewVault(strings.Repeat("ab", 32))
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
	return must(w.DB.CreateCryptoKey(context.Background(), sqlc.CreateCryptoKeyParams{
		ProjectID: projectID, Type: models.SigningCryptoKeyType, PublicKey: pair.Public, EncryptedPrivateKey: pair.EncryptedPrivate,
		Algorithm: pair.Algorithm, ExpiresAt: new(time.Now().Add(168 * time.Hour)),
	}))(w.tb, "create signing key")
}

// OrgMember adds actor to org.
func (w *World) OrgMember(org *models.Organization, actor *models.Actor, role models.OrganizationRole) {
	w.tb.Helper()
	w.ok(w.DB.AddOrganizationMember(context.Background(), sqlc.AddOrganizationMemberParams{
		OrganizationID: org.ID, ActorID: actor.ID, Role: role,
	}), "add organization member")
}

// Project creates a project owned by owner, or by org when there is one.
func (w *World) Project(owner *models.Actor, org *models.Organization, slug string) *models.Project {
	w.tb.Helper()
	in := sqlc.CreateProjectParams{OwnerID: &owner.ID, BrandSlug: slug, Name: slug, Metadata: json.RawMessage(`{}`)}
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
	w.ok(w.DB.AddProjectMember(context.Background(), sqlc.AddProjectMemberParams{
		ProjectID: project.ID, ActorID: actor.ID, Role: role, Metadata: json.RawMessage(`{}`),
	}), "add project member")
}

// PlatformRole gives actor a role on the platform.
func (w *World) PlatformRole(actor *models.Actor, role models.PlatformRole) {
	w.tb.Helper()
	must(w.DB.GivePlatformRole(context.Background(), sqlc.GivePlatformRoleParams{ActorID: actor.ID, Role: role}))(w.tb, "give platform role")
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
		w.tb.Fatalf("testseed: %s: %v", doing, err)
	}
}

func must[T any](v T, err error) func(testing.TB, string) T {
	return func(tb testing.TB, doing string) T {
		tb.Helper()
		if err != nil {
			tb.Fatal(fmt.Errorf("testseed: %s: %w", doing, err))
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
