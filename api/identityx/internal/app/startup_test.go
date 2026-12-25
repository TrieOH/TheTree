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

	"IdentityX/internal/audit"
	"IdentityX/internal/features/profiles"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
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
	w := testseed.New(t)
	project := w.AProject("startup")
	w.SigningKey(nil)
	w.SigningKey(&project.ID)

	var trips atomic.Int64
	cfg := w.Pool.Config().Copy()
	cfg.MaxConns = 1
	cfg.ConnConfig.DialFunc = func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
		return &tripConn{Conn: conn, trips: &trips}, err
	}
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	mustNoErrApp(t, "NewWithConfig", err)
	defer db.Close()
	mustNoErrApp(t, "Ping", db.Ping(ctx))

	trips.Store(0)
	got, err := loadStartup(ctx, db, time.Now().Add(-time.Hour))
	mustNoErrApp(t, "loadStartup", err)
	if n := trips.Load(); n != 1 {
		t.Errorf("startup took %d round trips, want 1", n)
	}

	// The same answers as asking one by one.
	active, err := w.DB.ListActiveCryptoKeys(ctx)
	mustNoErrApp(t, "ListActive", err)
	schema, err := w.DB.GetProfileSchema(ctx, sqlc.GetProfileSchemaParams{Scope: models.ProfileSchemaScopeOrganization, ProjectID: nil})
	mustNoErrApp(t, "Get schema", err)
	platformSchema, err := w.DB.GetProfileSchema(ctx, sqlc.GetProfileSchemaParams{Scope: models.ProfileSchemaScopeActor, ProjectID: nil})
	mustNoErrApp(t, "Get platform schema", err)
	if !reflect.DeepEqual(got.keys.Active, active) || len(active) != 2 {
		t.Errorf("active keys = %+v, want %+v", got.keys.Active, active)
	}
	if len(got.keys.Projects) != 1 || got.keys.Projects[0].ID != project.ID {
		t.Errorf("projects = %v, want only %v", got.keys.Projects, project.ID)
	}
	if !reflect.DeepEqual(&got.orgSchema, schema) {
		t.Errorf("organization schema = %+v, want %+v", got.orgSchema, schema)
	}
	if !reflect.DeepEqual(&got.platformSchema, platformSchema) {
		t.Errorf("platform schema = %+v, want %+v", got.platformSchema, platformSchema)
	}
	if !got.setupDone || len(got.orgProfilesBehind) != 0 || len(got.platformProfilesBehind) != 0 || got.keys.Swept != 0 {
		t.Errorf("setupDone %v, behind %d, swept %d; want true, 0, 0", got.setupDone, len(got.orgProfilesBehind), got.keys.Swept)
	}
}

func TestStartupFindsProfilesBehindAndSweepsKeys(t *testing.T) {
	ctx := context.Background()
	w := testseed.New(t)

	// An older organization schema, and a profile stamped with it.
	old := profiles.OrganizationSchema()
	old.Schema = []byte(`{"type":"object"}`)
	_, err := w.DB.UpsertProfileSchema(ctx, old)
	mustNoErrApp(t, "Upsert old schema", err)
	actor := w.Actor("org@startup.test")
	org := w.Org(actor, "startup").ID

	// And the same for the platform's actors.
	old = profiles.PlatformSchema()
	old.Schema = []byte(`{"type":"object"}`)
	_, err = w.DB.UpsertProfileSchema(ctx, old)
	mustNoErrApp(t, "Upsert old platform schema", err)
	_, err = w.DB.UpsertActorProfile(ctx, sqlc.UpsertActorProfileParams{
		ActorID: &actor.ID, Visibility: new(string(models.ProfileVisibilityPublic)), Profile: []byte(`{}`), SchemaVersion: 1,
	})
	mustNoErrApp(t, "Upsert actor profile", err)
	key := w.SigningKey(nil)
	_, err = w.DB.RetireCryptoKey(ctx, sqlc.RetireCryptoKeyParams{ID: key.ID, RotatedAt: new(time.Now().Add(-48 * time.Hour))})
	mustNoErrApp(t, "Retire", err)

	got, err := loadStartup(ctx, w.Pool, time.Now().Add(-time.Hour))
	mustNoErrApp(t, "loadStartup", err)
	if got.orgSchema.Version != 2 {
		t.Errorf("schema version = %d, want 2", got.orgSchema.Version)
	}
	if len(got.orgProfilesBehind) != 1 || got.orgProfilesBehind[0].OrganizationID != org {
		t.Errorf("behind = %+v, want the one organization profile", got.orgProfilesBehind)
	}
	if len(got.platformProfilesBehind) != 1 || got.platformProfilesBehind[0].ActorID != actor.ID {
		t.Errorf("platform behind = %+v, want the one actor profile", got.platformProfilesBehind)
	}
	if got.keys.Swept != 1 {
		t.Errorf("swept = %d, want 1", got.keys.Swept)
	}
}

func TestStartupRecordsOnlyTheSchemasItChanged(t *testing.T) {
	ctx := context.Background()
	w := testseed.New(t)
	boot := func() []models.AuditEntry {
		t.Helper()
		got, err := loadStartup(ctx, w.Pool, time.Now())
		mustNoErrApp(t, "loadStartup", err)
		got.recordSchemas(audit.AsSystem(ctx), w.Audit)
		entries, err := w.DB.ListPlatformAuditEntries(ctx, sqlc.ListPlatformAuditEntriesParams{IncludeRoutine: true, Lim: 10})
		mustNoErrApp(t, "list", err)
		return entries
	}
	// The organizations' has an older version already, the actors' is new.
	old := profiles.OrganizationSchema()
	old.Schema = []byte(`{"type":"object"}`)
	_, err := w.DB.UpsertProfileSchema(ctx, old)
	mustNoErrApp(t, "Upsert old schema", err)
	boot()
	got := boot()
	if len(got) != 2 {
		t.Fatalf("two boots with the same schemas left %d entries, want 2", len(got))
	}
	for i, want := range []struct{ before, after string }{
		{"null", `{"scope": "actor", "active": true, "version": 1}`},
		{`{"version": 1}`, `{"scope": "organization", "version": 2}`},
	} {
		before, after := "null", string(*got[i].After)
		if got[i].Before != nil {
			before = string(*got[i].Before)
		}
		if before != want.before || after != want.after || got[i].ActorKind != models.AuditActorSystem || got[i].ProjectID != nil {
			t.Errorf("entry %d: %s -> %s by %s, want %s -> %s by the system", i, before, after, got[i].ActorKind, want.before, want.after)
		}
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
