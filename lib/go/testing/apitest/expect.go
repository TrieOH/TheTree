package apitest

import (
	"encoding/json"
	"reflect"
	"strings"

	"github.com/TrieOH/ts/kit/testclient"
)

// Each check stops the test when it fails: what comes after needs it to be right.

// NoProblem checks that a request worked.
func (s *Suite) NoProblem(problem *testclient.Problem) {
	s.Helper()
	if problem != nil {
		s.Fatal(problem)
	}
}

// IsProblem checks that a request was refused with an error of the backend's.
// Many errors share a problem, like not-found, and only the detail tells them
// apart.
func (s *Suite) IsProblem(problem *testclient.Problem, err error) {
	s.Helper()
	want := s.start().Errors(err)
	if problem == nil {
		s.Fatalf("it worked, want %d %s", want.Status, want.Type)
	}
	if problem.Status != want.Status || problem.Slug() != want.Type {
		s.Fatalf("want %d %s, got %s", want.Status, want.Type, problem)
	}
	if problem.Detail != want.Detail {
		s.Fatalf("want %q, got %s", want.Detail, problem)
	}
}

// Equal checks that two values are the same.
func (s *Suite) Equal(got, want any) {
	s.Helper()
	if !reflect.DeepEqual(got, want) {
		s.Fatalf("got %v, want %v", got, want)
	}
}

// JSONEqual checks that two documents say the same, in any order.
func (s *Suite) JSONEqual(got json.RawMessage, want string) {
	s.Helper()
	var a, b any
	if json.Unmarshal(got, &a) != nil || json.Unmarshal([]byte(want), &b) != nil || !reflect.DeepEqual(a, b) {
		s.Fatalf("got %s, want %s", got, want)
	}
}

// HasNoField checks that a field is nowhere in an answer. A model can't tell: it
// drops what it doesn't have.
func (s *Suite) HasNoField(res testclient.Answer, field string) {
	s.Helper()
	if strings.Contains(string(res.Body), `"`+field+`":`) {
		s.Fatalf("%s has %q: %s", res.Request(), field, res.Body)
	}
}
