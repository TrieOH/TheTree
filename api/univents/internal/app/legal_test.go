package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"univents/internal/problems"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/httpserver"
)

func TestLegalSwitch(t *testing.T) {
	httpserver.UseProblems(problems.Mapper(nil), "http://univents.test")
	httpserver.UseOperationProblems(problems.Operations, true)
	overdue := idx.WithIdentity(t.Context(), &idx.Identity{
		Sub:                idx.Subject{Type: idx.HumanActorType},
		Cred:               idx.Credential{Type: idx.TokenCredentialType},
		LegalAcceptanceDue: new(time.Now().Add(-time.Minute)),
	})
	for required, want := range map[bool]int{true: http.StatusForbidden, false: http.StatusOK} {
		chains := map[string][]func(http.Handler) http.Handler{"ListMyPurchases": nil}
		err := guardLegal(chains, required)
		if err != nil {
			t.Fatal(err)
		}
		var handler http.Handler = http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
		for _, with := range chains["ListMyPurchases"] {
			handler = with(handler)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(overdue, http.MethodGet, "/", nil))
		if rec.Code != want || required != strings.Contains(rec.Body.String(), "/problems/legal-acceptance-overdue") {
			t.Errorf("required %v: %d %s, want %d", required, rec.Code, rec.Body, want)
		}
	}
}
