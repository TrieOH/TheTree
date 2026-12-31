package apitest

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// Answer is what a request got. What it checks fails the test at once.
type Answer struct {
	Status int
	Header http.Header
	Body   []byte

	tb      testing.TB
	request string
}

// Is checks the status.
func (a Answer) Is(status int) {
	a.tb.Helper()
	if a.Status != status {
		a.tb.Fatalf("%s: status %d, want %d: %s", a.request, a.Status, status, a.Body)
	}
}

// Into checks the status, and reads the JSON into v.
func (a Answer) Into(status int, v any) {
	a.tb.Helper()
	a.Is(status)
	err := json.Unmarshal(a.Body, v)
	if err != nil {
		a.tb.Fatalf("%s: %v: %s", a.request, err, a.Body)
	}
}

// Read checks the status, and gives the JSON as a T.
func (a Answer) Read[T any](status int) T {
	a.tb.Helper()
	var v T
	a.Into(status, &v)
	return v
}

// ID is the ID of what the request made.
func (a Answer) ID() string {
	a.tb.Helper()
	id := a.Read[struct{ ID string }](http.StatusCreated).ID
	if id == "" {
		a.tb.Fatalf("%s: no ID in %s", a.request, a.Body)
	}
	return id
}

// Problem checks that it was refused, with the problem of that slug.
func (a Answer) Problem(status int, slug string) {
	a.tb.Helper()
	_, got, _ := strings.Cut(a.Read[struct{ Type string }](status).Type, "/problems/")
	if got != slug {
		a.tb.Fatalf("%s: problem %q, want %q: %s", a.request, got, slug, a.Body)
	}
}
