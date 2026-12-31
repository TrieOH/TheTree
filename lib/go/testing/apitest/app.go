// Package apitest starts a whole backend in a test, and sends it requests.
//
//	app := apitest.Open(t, backend.App{...})
//	ana := app.As(identityx.Person().Token())
//	ana.Call("POST", "/forms", apitest.Object{"name": "Signup"}).Is(201)
//	form := ana.Call("GET", "/forms/1", nil).Read[models.Form](200)
package apitest

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/database"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Object is a JSON object.
type Object = map[string]any

// App is a running backend. Its own requests aren't signed in.
type App struct {
	*Client

	Handler http.Handler
}

// Open puts a backend together as in production. It closes when the test ends.
func Open(tb testing.TB, app backend.App) *App {
	tb.Helper()
	handler, closeAll, err := backend.Open(context.Background(), app)
	if err != nil {
		tb.Fatalf("open %s: %v", app.Name, err)
	}
	tb.Cleanup(func() {
		err := closeAll(context.Background())
		if err != nil {
			tb.Errorf("close %s: %v", app.Name, err)
		}
	})
	return &App{Client: &Client{tb: tb, handler: handler, header: http.Header{}}, Handler: handler}
}

// Postgres is the module that gives the backend a test's database.
func Postgres(pool *pgxpool.Pool, constraints map[string]error) backend.Module {
	return backend.Module{Name: "postgres", Open: func(_ context.Context, d *backend.Deps) (backend.Close, error) {
		database.UseConstraints(constraints)
		d.DB = pool
		return backend.NoClose, nil
	}}
}

// Client sends requests, always with the same headers.
type Client struct {
	tb      testing.TB
	handler http.Handler
	header  http.Header
}

// With is another client, with one more header.
func (c *Client) With(name, value string) *Client {
	header := c.header.Clone()
	header.Set(name, value)
	return &Client{tb: c.tb, handler: c.handler, header: header}
}

// As is another client, signed in with a token.
func (c *Client) As(token string) *Client { return c.With("Authorization", "Bearer "+token) }

// WithKey is another client, with an API key.
func (c *Client) WithKey(key string) *Client { return c.With("X-Api-Key", key) }

// Call sends a request. Its body is sent as JSON, unless it's a string or bytes,
// which go as they are. A path can have a query.
func (c *Client) Call(method, path string, body any) Answer {
	c.tb.Helper()
	request := httptest.NewRequestWithContext(c.tb.Context(), method, path, bytes.NewReader(c.encode(body)))
	request.Header = c.header.Clone()
	if body != nil && request.Header.Get("Content-Type") == "" {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	c.handler.ServeHTTP(recorder, request)
	return Answer{
		Status: recorder.Code, Header: recorder.Header(), Body: recorder.Body.Bytes(),
		tb: c.tb, request: method + " " + path,
	}
}

func (c *Client) encode(body any) []byte {
	c.tb.Helper()
	switch raw := body.(type) {
	case nil:
		return nil
	case []byte:
		return raw
	case string:
		return []byte(raw)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		c.tb.Fatalf("encode the body: %v", err)
	}
	return raw
}
