package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"IdentityX/internal/problems"
	"IdentityX/internal/setup"

	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/openapispec"
	"github.com/TrieOH/ts/kit/validator"
)

// TestSetupGuardBlocksUntilSetup pins the guard: before setup completes,
// every operation but the /auth/setup pair answers 503.
func TestSetupGuardBlocksUntilSetup(t *testing.T) {
	validator.SetupValidator()
	st := setup.NewState(func(context.Context) (bool, error) { return false, nil })
	r := newTestRouter(t, serverFrom(operations{}), testPrimitives(), st)

	// The stub JWT middleware puts no access token in the context, so
	// after setup logout answers 401 before reaching the nil operations.
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/auth/logout", nil)
	req.Header.Set("Authorization", "token")
	req.Header.Set("Refresh-Token", "token")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("want 503 before setup, got %d %s", rec.Code, rec.Body.String())
	}

	st.MarkComplete()
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code == http.StatusServiceUnavailable {
		t.Fatalf("guard still blocking after setup: %s", rec.Body.String())
	}
}

// runChain serves one request through chain and reports whether it reached
// the handler.
func runChain(ctx context.Context, chain []func(http.Handler) http.Handler) (reached bool) {
	var next http.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached = true
		w.WriteHeader(http.StatusNoContent)
	})
	for _, mw := range slices.Backward(chain) {
		next = mw(next)
	}
	next.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil))
	return reached
}

// guardedChains is gs on every operation of the spec, and nothing else.
func guardedChains(t *testing.T, gs []httpserver.Guard) map[string][]func(http.Handler) http.Handler {
	t.Helper()
	chains := map[string][]func(http.Handler) http.Handler{}
	for _, op := range problems.Operations {
		chains[openapispec.GeneratedID(op.OperationID)] = nil
	}
	err := httpserver.AddGuards(chains, gs...)
	if err != nil {
		t.Fatal(err)
	}
	return chains
}

func TestSetupGuardLetsOnlyTheSetupRoutesThrough(t *testing.T) {
	chains := guardedChains(t, guards(setup.NewState(nil), nil, nil, httpserver.Authenticators{})) // setup not done
	for id, chain := range chains {
		want := id == "GetSetup" || id == "PostSetup"
		if reached := runChain(t.Context(), chain); reached != want {
			t.Errorf("%s: reached %v before setup, want %v", id, reached, want)
		}
	}
	for id, chain := range guardedChains(t, guards(completedSetup(), nil, nil, httpserver.Authenticators{})) {
		if reached := runChain(t.Context(), chain); !reached {
			t.Errorf("%s must pass once setup is done", id)
		}
	}
}
