package app

import (
	"fmt"
	"net/http"
	"testing"

	"IdentityX/gen/errs"
	"IdentityX/gen/problems"

	"github.com/TrieOH/ts/kit/database"
)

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
