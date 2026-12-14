package errmap

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"IdentityX/errs"
	"IdentityX/internal/problems"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpserver"
)

// TestConstraintErrorsAreMapped — every constraint's named error answers,
// through the whole mapper, with a declared problem of its own status: a
// unique violation is a 409, a check a 400. A constraint error no problem
// answers would be a generic 500.
func TestConstraintErrorsAreMapped(t *testing.T) {
	m := problems.Mapper(Problem)
	for name, named := range problems.Constraints() {
		class, want := database.ErrCheckViolation, http.StatusBadRequest
		if len(name) >= 5 && name[:5] == "uniq_" {
			class, want = database.ErrUniqueViolation, http.StatusConflict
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

// TestMostSpecificErrorWins — a named error beats the missing row it wraps.
func TestMostSpecificErrorWins(t *testing.T) {
	m := problems.Mapper(Problem)
	err := fmt.Errorf("login: %w", fmt.Errorf("%w: %w", errs.ErrInvalidCredentials, database.ErrNotFound))
	if got := m(err).Status; got != http.StatusUnauthorized {
		t.Fatalf("got %d, want 401", got)
	}
	missing := fmt.Errorf("%w: %w", errs.ErrActorNotFound, database.ErrNotFound)
	if got := m(missing).Status; got != http.StatusNotFound {
		t.Fatalf("got %d, want 404", got)
	}
}

// TestAuthErrorsAreMapped — every error IdentityX's auth step can reject
// a request with (the harness middlewares, token verification and API-key
// authentication) answers with its declared problem, never the generic
// 500: the auth middleware writes them through the mapper.
func TestAuthErrorsAreMapped(t *testing.T) {
	m := problems.Mapper(Problem)
	for _, err := range []error{
		httpserver.ErrMissingBearer,
		httpserver.ErrMissingAPIKey,
		httpserver.ErrNoCredentials,
		fmt.Errorf("%w: %w", errs.ErrInvalidToken, errors.New("token is malformed")),
		errs.ErrMissingKID,
		errs.ErrInvalidKID,
		errs.ErrOutdatedToken,
		errs.ErrSigningKeyRevoked,
		errs.ErrSigningKeyRetired,
		errs.ErrTokenRevoked,
		errs.ErrTokenExpired,
		errs.ErrInvalidAPIKey,
		errs.ErrAPIKeyExpired,
	} {
		if got := m(err).Status; got != http.StatusUnauthorized {
			t.Errorf("%v: got %d, want 401", err, got)
		}
	}
}
