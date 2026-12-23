package app

import (
	"context"
	"fmt"
	"io"
	"net"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"IdentityX/internal/features/profiles"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testrepos"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/testdb"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// tripConn counts round trips: a write that follows a read.
type tripConn struct {
	net.Conn

	trips   *atomic.Int64
	waiting atomic.Bool
}

func (c *tripConn) Write(b []byte) (int, error) {
	if !c.waiting.Swap(true) {
		c.trips.Add(1)
	}
	return c.Conn.Write(b)
}

func (c *tripConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	if n > 0 {
		c.waiting.Store(false)
	}
	return n, err
}

func TestStartupLoadsEverythingInOneRoundTrip(t *testing.T) {
	ctx := context.Background()
	base := testdb.Postgres(t, "../../db/migrations")

	seed := testrepos.New(sqlc.New(base))
	email := new("owner@startup.test")
	owner, err := seed.Actors.Register(ctx, models.Actor{Email: email, AuthMethod: models.PasswordAuthMethod, PasswordHash: new("x"), Type: models.HumanActorType})
	mustNoErrApp(t, "Register", err)
	project, err := seed.Projects.Create(ctx, models.Project{OwnerID: owner.ID, Name: "Startup", BrandSlug: "startup", Metadata: []byte("{}")})
	mustNoErrApp(t, "Create project", err)
	for _, scope := range []*uuid.UUID{nil, &project.ID} {
		pair, err := testVault.GenerateKeyPair("signing")
		mustNoErrApp(t, "GenerateKeyPair", err)
		_, err = seed.CryptoKeys.Create(ctx, scope, pair, "signing", new(time.Now().Add(time.Hour)))
		mustNoErrApp(t, "Create key", err)
	}

	var trips atomic.Int64
	cfg := base.Config().Copy()
	cfg.MaxConns = 1
	cfg.ConnConfig.DialFunc = func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
		return &tripConn{Conn: conn, trips: &trips}, err
	}
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	mustNoErrApp(t, "NewWithConfig", err)
	defer db.Close()
	mustNoErrApp(t, "Ping", db.Ping(ctx))

	r := testrepos.New(sqlc.New(db))
	repos := startupRepos{keys: r.CryptoKeys, projects: r.Projects, schemas: r.ProfileSchemas, profiles: r.Profiles}
	trips.Store(0)
	got, err := loadStartup(ctx, db, repos, time.Now().Add(-time.Hour))
	mustNoErrApp(t, "loadStartup", err)
	if n := trips.Load(); n != 1 {
		t.Errorf("startup took %d round trips, want 1", n)
	}

	// The same answers as asking one by one.
	active, err := seed.CryptoKeys.ListActive(ctx)
	mustNoErrApp(t, "ListActive", err)
	schema, err := seed.ProfileSchemas.Get(ctx, models.ProfileSchemaScopeOrganization, nil)
	mustNoErrApp(t, "Get schema", err)
	if !reflect.DeepEqual(got.keys.Active, active) || len(active) != 2 {
		t.Errorf("active keys = %+v, want %+v", got.keys.Active, active)
	}
	if !reflect.DeepEqual(got.keys.Projects, []uuid.UUID{project.ID}) {
		t.Errorf("projects = %v, want only %v", got.keys.Projects, project.ID)
	}
	if !reflect.DeepEqual(&got.orgSchema, schema) {
		t.Errorf("organization schema = %+v, want %+v", got.orgSchema, schema)
	}
	if !got.setupDone || len(got.orgProfilesBehind) != 0 || got.keys.Swept != 0 {
		t.Errorf("setupDone %v, behind %d, swept %d; want true, 0, 0", got.setupDone, len(got.orgProfilesBehind), got.keys.Swept)
	}
}

func TestStartupFindsOrgProfilesBehindAndSweepsKeys(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t, "../../db/migrations")
	r := testrepos.New(sqlc.New(db))

	// An older organization schema, and a profile stamped with it.
	old := profiles.OrganizationSchema()
	old.Schema = []byte(`{"type":"object"}`)
	_, err := r.ProfileSchemas.Upsert(ctx, old)
	mustNoErrApp(t, "Upsert old schema", err)
	email := new("org@startup.test")
	owner, err := r.Actors.Register(ctx, models.Actor{Email: email, AuthMethod: models.PasswordAuthMethod, PasswordHash: new("x"), Type: models.HumanActorType})
	mustNoErrApp(t, "Register", err)
	var org uuid.UUID
	err = db.QueryRow(ctx, `INSERT INTO organizations (owner_id, name) VALUES ($1, 'Startup') RETURNING id`, owner.ID).Scan(&org)
	mustNoErrApp(t, "Insert organization", err)
	_, err = db.Exec(ctx, `INSERT INTO profiles (organization_id, profile, schema_version, handle, visibility) VALUES ($1, '{}', 1, 'startup', 'public')`, org)
	mustNoErrApp(t, "Insert profile", err)
	pair, err := testVault.GenerateKeyPair("signing")
	mustNoErrApp(t, "GenerateKeyPair", err)
	key, err := r.CryptoKeys.Create(ctx, nil, pair, "signing", nil)
	mustNoErrApp(t, "Create key", err)
	_, err = r.CryptoKeys.Retire(ctx, key.ID, time.Now().Add(-48*time.Hour))
	mustNoErrApp(t, "Retire", err)

	repos := startupRepos{keys: r.CryptoKeys, projects: r.Projects, schemas: r.ProfileSchemas, profiles: r.Profiles}
	got, err := loadStartup(ctx, db, repos, time.Now().Add(-time.Hour))
	mustNoErrApp(t, "loadStartup", err)
	if got.orgSchema.Version != 2 {
		t.Errorf("schema version = %d, want 2", got.orgSchema.Version)
	}
	if len(got.orgProfilesBehind) != 1 || got.orgProfilesBehind[0].OrganizationID != org {
		t.Errorf("behind = %+v, want the one organization profile", got.orgProfilesBehind)
	}
	if got.keys.Swept != 1 {
		t.Errorf("swept = %d, want 1", got.keys.Swept)
	}
}

func TestStartupRetriesOnlyADatabaseThatIsNotReady(t *testing.T) {
	for name, c := range map[string]struct {
		err  error
		want bool
	}{
		"connection dropped": {io.ErrUnexpectedEOF, true},
		"starting up":        {&pgconn.PgError{Code: "57P03"}, true},
		"too many clients":   {fmt.Errorf("query: %w", &pgconn.PgError{Code: "53300"}), true},
		"missing column":     {&database.SchemaError{Err: &pgconn.PgError{Code: "42703"}}, false},
		"broken query":       {&pgconn.PgError{Code: "42601"}, false},
	} {
		if got := databaseUnready(c.err); got != c.want {
			t.Errorf("%s: databaseUnready = %v, want %v", name, got, c.want)
		}
	}
}
