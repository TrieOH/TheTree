package app

import (
	"fmt"
	"net/http"
	"testing"

	"IdentityX/gen/errs"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
)

// TestMostSpecificErrorWins — a named error beats the missing row it wraps.
func TestMostSpecificErrorWins(t *testing.T) {
	m := New(Config{}).Errors
	err := fmt.Errorf("login: %w", fmt.Errorf("%w: %w", errs.ErrInvalidCredentials, database.ErrNotFound))
	if got := m(err).Status; got != http.StatusUnauthorized {
		t.Fatalf("got %d, want 401", got)
	}
	missing := fmt.Errorf("%w: %w", errs.ErrActorNotFound, database.ErrNotFound)
	if got := m(missing).Status; got != http.StatusNotFound {
		t.Fatalf("got %d, want 404", got)
	}
	// One that only Problem knows.
	if got := m(&models.ProviderNotConfiguredError{}).Status; got == http.StatusInternalServerError {
		t.Fatalf("got %d, want its own problem", got)
	}
}
