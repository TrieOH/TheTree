package app

import (
	"net/http"
	"testing"

	"github.com/TrieOH/ts/kit/httpserver"

	"github.com/TrieOH/ts/kit/validator"
)

// schemaTestRouter mounts the real strict middleware stack over an empty
// Operations set: bodies that decode go through the chain and die at the
// platform-only scope checker (no identity in context), while malformed
// bodies are rejected before the chain ever runs.
func schemaTestRouter(t *testing.T) http.Handler {
	t.Helper()
	validator.SetupValidator()
	st := completedSetup()
	server := serverFrom(operations{})
	return newTestRouter(t, server, httpserver.Primitives{
		JWT:    mwJWT,
		APIKey: mwJWT,
		Any:    mwAnyAuth,
		Scopes: testScopeCheckers(),
	}, st)
}
