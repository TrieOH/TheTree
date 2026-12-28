package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"IdentityX/gen/problems"
	"IdentityX/internal/features/authn"

	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/openapispec"
)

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
	chains := guardedChains(t, (&Features{}).guards(&parts{}, authn.NewState(nil), httpserver.Authenticators{})) // setup not done
	for id, chain := range chains {
		want := id == "GetSetup" || id == "PostSetup"
		if reached := runChain(t.Context(), chain); reached != want {
			t.Errorf("%s: reached %v before setup, want %v", id, reached, want)
		}
	}
	done := authn.NewState(nil)
	done.MarkComplete()
	for id, chain := range guardedChains(t, (&Features{}).guards(&parts{}, done, httpserver.Authenticators{})) {
		if reached := runChain(t.Context(), chain); !reached {
			t.Errorf("%s must pass once setup is done", id)
		}
	}
}
