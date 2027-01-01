package apitest

import (
	"reflect"
	"strings"
	"testing"

	"lib/testing/mailtest"
	"lib/testing/pgtest"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/jobs/jobstest"
	"github.com/TrieOH/ts/kit/testclient"
)

// Suite is what the tests of every backend have: the running app and its
// requests, and the database, the mail and the jobs around it. A backend embeds
// it in a suite of its own, which says how to start that backend.
type Suite struct {
	*testing.T
	// Client isn't signed in.
	*testclient.Client

	DB   *pgtest.Database
	Mail *mailtest.Inbox
	Jobs *jobstest.Queue

	start func() backend.App
}

// Backend is a suite that embeds Suite.
type Backend interface {
	// Migrated is an empty database of the backend.
	Migrated(tb testing.TB) *pgtest.Database
	// Backend is the app, over the suite's DB, Mail and Jobs.
	Backend() backend.App

	base() *Suite
}

func (s *Suite) base() *Suite { return s } //nolint:unused // Run calls it, through Backend

// Deploy starts the app again over the same database, as a deploy does.
func (s *Suite) Deploy() {
	s.Helper()
	s.DeployApp(s.start())
}

// DeployApp is Deploy for another release of the app, or other settings.
// Whoever is signed in still asks the one from before.
func (s *Suite) DeployApp(app backend.App) {
	s.Helper()
	s.Client = testclient.New(s.T, Open(s.T, app).Handler)
}

// Run runs each Test method of a suite, with an app and a database of its own.
//
// BeforeAll runs once, and every test starts from a copy of the database it
// leaves. BeforeEach and AfterEach run around each test, and AfterAll at the end.
func Run(t *testing.T, suite Backend) {
	t.Helper()
	kind := reflect.TypeOf(suite).Elem()
	if kind.NumField() != 1 {
		t.Fatalf("%s has fields of its own: what a hook makes goes in the database", kind.Name())
	}
	// on is a new suite with its app running over a database.
	on := func(t *testing.T, database *pgtest.Database) (suite reflect.Value, stop func()) {
		t.Helper()
		suite = reflect.New(kind)
		s := suite.Interface().(Backend)
		base := s.base()
		base.T, base.DB, base.Mail, base.Jobs, base.start = t, database, mailtest.Start(t).Inbox(t), jobstest.New(), s.Backend
		app, stop := open(t, s.Backend())
		base.Client = testclient.New(t, app.Handler)
		return suite, stop
	}
	seeded := suite.Migrated(t)
	// once isn't a test of its own, so it also runs when only one test does.
	once := func(hook string) {
		if _, has := reflect.PointerTo(kind).MethodByName(hook); has {
			all, stop := on(t, seeded)
			defer stop()
			call(all, hook)
		}
	}

	once("BeforeAll")
	for method := range reflect.PointerTo(kind).Methods() {
		name, ok := strings.CutPrefix(method.Name, "Test")
		if !ok {
			continue
		}
		t.Run(name, func(t *testing.T) {
			one, stop := on(t, seeded.Copy(t))
			t.Cleanup(stop)
			t.Cleanup(func() { call(one, "AfterEach") })
			call(one, "BeforeEach")
			call(one, method.Name)
		})
	}
	once("AfterAll")
}

// call runs a method, if the suite has it.
func call(suite reflect.Value, method string) {
	if m := suite.MethodByName(method); m.IsValid() {
		m.Call(nil)
	}
}
