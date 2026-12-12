package app_test

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"univents/internal/problems"

	kit "github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpserver"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

// TestConstraintErrorsAreMapped — every constraint's named error answers,
// through the whole mapper, with a declared problem of its own status: a
// unique index (uniq_*, idx_*) or an exclusion (excl_*) is a 409, a
// check a 400.
func TestConstraintErrorsAreMapped(t *testing.T) {
	m := problems.Mapper(nil)
	for name, named := range problems.Constraints() {
		class, want := database.ErrCheckViolation, http.StatusBadRequest
		switch {
		case strings.HasPrefix(name, "uniq_"), strings.HasPrefix(name, "idx_"):
			class, want = database.ErrUniqueViolation, http.StatusConflict
		case strings.HasPrefix(name, "excl_"):
			class, want = database.ErrExclusionViolation, http.StatusConflict
		}
		// The bare error catches a missing case; the violation checks the
		// mapper still finds the named error inside it.
		for _, err := range []error{named, &database.ViolationError{Named: named, Class: class}} {
			got := m(err).Status
			if got != want {
				t.Errorf("%s (%v): got %d, want %d", name, named, got, want)
			}
		}
	}
}

// TestAuthErrorsAreMapped — every error the auth step can reject a request
// with (the harness middlewares, the IdentityX SDK's token checks and the
// identityx kit's authenticators) answers with its declared problem, never
// the generic 500: the auth middleware writes them through the mapper.
func TestAuthErrorsAreMapped(t *testing.T) {
	m := problems.Mapper(nil)
	cases := []struct {
		err  error
		want int
	}{
		{httpserver.ErrMissingBearer, http.StatusUnauthorized},
		{httpserver.ErrMissingAPIKey, http.StatusUnauthorized},
		{httpserver.ErrNoCredentials, http.StatusUnauthorized},
		{&idx.InvalidTokenError{Cause: errors.New("token is malformed")}, http.StatusUnauthorized},
		{&idx.InvalidTokenError{Cause: &idx.KeyNotFoundError{Kid: "k1"}}, http.StatusUnauthorized},
		{&idx.TokenExpiredError{ExpiredAt: time.Now()}, http.StatusUnauthorized},
		{&idx.TokenNotYetValidError{ValidAt: time.Now()}, http.StatusUnauthorized},
		{&idx.InvalidIssuerError{Got: "x", Expected: "y"}, http.StatusUnauthorized},
		{kit.ErrInvalidAPIKey, http.StatusUnauthorized},
		{kit.ErrAPIKeysNotAccepted, http.StatusUnauthorized},
		{kit.ErrEmailNotVerified, http.StatusUnauthorized},
		{fmt.Errorf("%w: %w", kit.ErrIntrospectionFailed, errors.New("dial tcp: refused")), http.StatusServiceUnavailable},
	}
	for _, tc := range cases {
		if got := m(tc.err).Status; got != tc.want {
			t.Errorf("%v: got %d, want %d", tc.err, got, tc.want)
		}
	}
}
