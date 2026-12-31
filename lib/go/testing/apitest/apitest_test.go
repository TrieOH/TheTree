package apitest_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"

	"lib/testing/apitest"

	fp "github.com/MintzyG/problematic"
	"github.com/TrieOH/ts/kit/backend"
	"github.com/go-chi/chi/v5"
)

const spec = `{"openapi":"3.1.0","info":{"title":"Echo","version":"1"},"paths":{}}`

// seen is a request, as the backend saw it.
type seen struct{ Body, Type, Token, Key, Query string }

// echo is a backend that answers with what it was sent.
func echo(modules ...backend.Module) backend.App {
	return backend.App{
		Name: "echo", Spec: []byte(spec), Modules: modules,
		Build: func(_ context.Context, _ *backend.Deps, r chi.Router) error {
			r.Post("/echo", func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				answer(w, http.StatusOK, seen{
					string(body), r.Header.Get("Content-Type"), r.Header.Get("Authorization"), r.Header.Get("X-Api-Key"), r.URL.RawQuery,
				})
			})
			r.Post("/things", func(w http.ResponseWriter, _ *http.Request) {
				answer(w, http.StatusCreated, apitest.Object{"id": "t1"})
			})
			r.Get("/things/2", func(w http.ResponseWriter, _ *http.Request) {
				answer(w, http.StatusNotFound, apitest.Object{"type": "https://echo.test/problems/thing-not-found"})
			})
			return nil
		},
	}
}

func answer(w http.ResponseWriter, status int, body any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func TestCall(t *testing.T) {
	app := apitest.Open(t, echo())
	ana := app.As("ana")

	for name, c := range map[string]struct {
		client *apitest.Client
		body   any
		want   seen
	}{
		"nobody":     {app.Client, nil, seen{}},
		"JSON":       {app.Client, apitest.Object{"a": 1}, seen{Body: `{"a":1}`, Type: "application/json"}},
		"as it is":   {app.Client, `{"a":`, seen{Body: `{"a":`, Type: "application/json"}},
		"signed in":  {ana, nil, seen{Token: "Bearer ana"}},
		"with a key": {app.WithKey("k1"), nil, seen{Key: "k1"}},
		"both":       {ana.WithKey("k1"), nil, seen{Token: "Bearer ana", Key: "k1"}},
		"own type":   {app.With("Content-Type", "text/csv"), "a,b", seen{Body: "a,b", Type: "text/csv"}},
	} {
		t.Run(name, func(t *testing.T) {
			got := c.client.Call("POST", "/echo", c.body).Read[seen](http.StatusOK)
			if got != c.want {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}

	if got := app.Call("POST", "/echo?page=2", nil).Read[seen](http.StatusOK).Query; got != "page=2" {
		t.Errorf("query %q", got)
	}
}

func TestAnswer(t *testing.T) {
	app := apitest.Open(t, echo())
	if id := app.Call("POST", "/things", nil).ID(); id != "t1" {
		t.Errorf("ID %q", id)
	}
	app.Call("GET", "/things/2", nil).Problem(http.StatusNotFound, "thing-not-found")
	app.Call("GET", "/nowhere", nil).Is(http.StatusNotFound)
}

func TestOpenClosesWithTheTest(t *testing.T) {
	closed := false
	t.Run("a test", func(t *testing.T) {
		apitest.Open(t, echo(backend.Module{Name: "test", Open: func(context.Context, *backend.Deps) (backend.Close, error) {
			return func(context.Context) error { closed = true; return nil }, nil
		}}))
		if closed {
			t.Error("closed too early")
		}
	})
	if !closed {
		t.Error("still open")
	}
}

// refusal records what a check says, in place of failing the test.
type refusal struct {
	testing.TB

	said bool
}

func (r *refusal) Fatalf(string, ...any) { r.said = true; panic(r) }

// Every check has to be able to fail.
func TestAnswerRefuses(t *testing.T) {
	for name, check := range map[string]func(*apitest.App){
		"status":       func(app *apitest.App) { app.Call("POST", "/things", nil).Is(http.StatusOK) },
		"ID":           func(app *apitest.App) { app.Call("POST", "/echo", nil).ID() },
		"not JSON":     func(app *apitest.App) { app.Call("POST", "/things", nil).Read[int](http.StatusCreated) },
		"problem":      func(app *apitest.App) { app.Call("GET", "/things/2", nil).Problem(http.StatusNotFound, "thing") },
		"body to send": func(app *apitest.App) { app.Call("POST", "/echo", func() {}) },
	} {
		t.Run(name, func(t *testing.T) {
			r := &refusal{TB: t}
			app := apitest.Open(r, echo())
			func() {
				defer func() { _ = recover() }()
				check(app)
			}()
			if !r.said {
				t.Error("it passed")
			}
		})
	}
}

func TestErrors(t *testing.T) {
	taken, wrong, odd, late := errors.New("taken"), errors.New("wrong"), errors.New("odd"), errors.New("late")
	apitest.Errors{
		Mapper: func(err error) *fp.Problem {
			for _, known := range []struct {
				err    error
				status int
			}{
				{taken, http.StatusConflict}, {wrong, http.StatusBadRequest}, {odd, http.StatusTeapot}, {late, http.StatusForbidden},
			} {
				if errors.Is(err, known.err) {
					return &fp.Problem{Status: known.status}
				}
			}
			return &fp.Problem{Status: http.StatusUnauthorized}
		},
		Constraints: map[string]error{"uniq_names": taken, "chk_age": wrong, "chk_odd": odd},
		Statuses:    map[string]int{"chk_odd": http.StatusTeapot},
		Forbidden:   []error{late},
	}.Check(t)
}
