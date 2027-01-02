package apitest_test

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"lib/testing/apitest"
	"lib/testing/pgtest"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/testclient"
	"github.com/go-chi/chi/v5"
)

// Notes is a suite of a backend that only says hello.
type Notes struct{ notesSuite }

type notesSuite struct{ apitest.Suite }

func (s *notesSuite) Migrated(tb testing.TB) *pgtest.Database {
	tb.Helper()
	return pgtest.Start(tb).Empty(tb)
}

func (s *notesSuite) Backend() backend.App {
	return backend.App{
		Name: "notes", Spec: []byte(spec),
		Build: func(_ context.Context, _ *backend.Deps, r chi.Router) error {
			r.Get("/hello", func(w http.ResponseWriter, _ *http.Request) { answer(w, http.StatusOK, "hello") })
			return nil
		},
	}
}

// ran is what ran, in order.
var ran []string

func TestRun(t *testing.T) {
	ran = nil
	apitest.Run(t, new(Notes))
	want := []string{"before all", "before", "A", "after", "before", "AtOnce", "after", "before", "B", "after", "after all"}
	if t.Failed() || t.Skipped() {
		return
	}
	if len(ran) != len(want) {
		t.Fatalf("ran %q, want %q", ran, want)
	}
	for i := range want {
		if ran[i] != want[i] {
			t.Fatalf("ran %q, want %q", ran, want)
		}
	}
}

func (s *Notes) BeforeAll() {
	ran = append(ran, "before all")
	s.DB.Exec(s, `CREATE TABLE notes (text TEXT)`)
	s.DB.Exec(s, `INSERT INTO notes VALUES ('seeded')`)
}

func (s *Notes) BeforeEach() { ran = append(ran, "before") }
func (s *Notes) AfterEach()  { ran = append(ran, "after") }
func (s *Notes) AfterAll()   { ran = append(ran, "after all") }

// Both tests delete what BeforeAll made: each has its own copy.
func (s *Notes) TestA() { s.deletes("A") }
func (s *Notes) TestB() { s.deletes("B") }

func (s *Notes) deletes(name string) {
	ran = append(ran, name)
	s.Equal(s.DB.Exec(s, `DELETE FROM notes`), int64(1))
	s.Deploy()
	_, problem := s.Call("GET", "/hello", nil).Model[string]()
	s.NoProblem(problem)
}

func (s *Notes) TestAtOnce() {
	ran = append(ran, "AtOnce")
	var mu sync.Mutex
	places := 3
	refused := s.AtOnce(10, func(int) *testclient.Problem {
		mu.Lock()
		defer mu.Unlock()
		if places == 0 {
			return &testclient.Problem{}
		}
		places--
		return nil
	})
	s.Equal(len(refused), 7)
}
