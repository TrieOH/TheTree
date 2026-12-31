package apitest

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"testing"
	"time"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"

	fp "github.com/MintzyG/problematic"
	"github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpserver"
)

// Errors are the ones a backend has to answer with a problem of their own. One
// that its mapper forgets is a generic 500.
type Errors struct {
	Mapper      fp.ErrorMapper
	Constraints map[string]error // problems.Constraints()
	// Statuses are the constraints that answer with another status than their
	// kind's: 409 for a unique one or an exclusion, 400 for a check.
	Statuses map[string]int
	// Unauthorized are the errors of the backend's own authentication, on top
	// of the kit's.
	Unauthorized []error
	// Forbidden are the errors that refuse somebody signed in before the
	// operation, like identityx.LegalGuard's.
	Forbidden []error
	// IdentityX says that people sign in with IdentityX, through the kit's
	// module.
	IdentityX bool
}

// Check checks that each one answers with its status.
func (e Errors) Check(t *testing.T) {
	t.Helper()
	t.Run("constraints", e.constraints)
	t.Run("authentication", e.authentication)
}

func (e Errors) want(t *testing.T, status int, all ...error) {
	t.Helper()
	for _, err := range all {
		if got := e.Mapper(err).Status; got != status {
			t.Errorf("%v: got %d, want %d", err, got, status)
		}
	}
}

// unique are the names of unique indexes and exclusions.
var unique = regexp.MustCompile(`^(uniq|idx|excl)_|_(key|idx)$`)

func (e Errors) constraints(t *testing.T) {
	for name, named := range e.Constraints {
		kind, status := database.ErrCheckViolation, http.StatusBadRequest
		if unique.MatchString(name) {
			kind, status = database.ErrUniqueViolation, http.StatusConflict
		}
		if own, ok := e.Statuses[name]; ok {
			status = own
		}
		// Alone, and inside of the database's error.
		e.want(t, status, named, &database.ViolationError{Named: named, Class: kind})
	}
}

func (e Errors) authentication(t *testing.T) {
	e.want(t, http.StatusUnauthorized, httpserver.ErrMissingBearer, httpserver.ErrMissingAPIKey, httpserver.ErrNoCredentials)
	e.want(t, http.StatusUnauthorized, e.Unauthorized...)
	e.want(t, http.StatusForbidden, e.Forbidden...)
	if !e.IdentityX {
		return
	}
	e.want(t, http.StatusUnauthorized,
		&idx.InvalidTokenError{Cause: errors.New("token is malformed")},
		&idx.InvalidTokenError{Cause: &idx.KeyNotFoundError{Kid: "k1"}},
		&idx.TokenExpiredError{ExpiredAt: time.Now()},
		&idx.TokenNotYetValidError{ValidAt: time.Now()},
		&idx.InvalidIssuerError{Got: "x", Expected: "y"},
		identityx.ErrInvalidAPIKey, identityx.ErrAPIKeysNotAccepted, identityx.ErrEmailNotVerified,
	)
	e.want(t, http.StatusServiceUnavailable, fmt.Errorf("%w: %w", identityx.ErrIntrospectionFailed, errors.New("dial tcp: refused")))
}
