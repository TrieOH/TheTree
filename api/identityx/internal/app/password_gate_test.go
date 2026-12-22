package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"IdentityX/internal/app/errmap"
	"IdentityX/internal/problems"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/openapispec"
)

func TestPasswordSetupGateDecisions(t *testing.T) {
	httpserver.UseProblems(problems.Mapper(errmap.Problem), "http://identityx.test")
	human := models.Subject{ID: uuid.New(), Type: models.HumanActorType}
	service := models.Subject{ID: uuid.New(), Type: models.ServiceActorType}
	token := models.Credential{Type: models.TokenCredentialType}
	apiKey := models.Credential{Type: models.APIKeyCredentialType}

	cases := []struct {
		name      string
		ident     *models.Identity
		hasNow    bool
		wantBlock bool
		wantCheck bool
	}{
		{"public route, no caller", nil, false, false, false},
		{"human with a password", &models.Identity{Sub: human, Cred: token, HasPassword: true}, false, false, false},
		{"flagged human still without one", &models.Identity{Sub: human, Cred: token, PasswordSetupRequired: true}, false, true, true},
		{"flagged human that set one since", &models.Identity{Sub: human, Cred: token, PasswordSetupRequired: true}, true, false, true},
		{"service actor", &models.Identity{Sub: service, Cred: token, PasswordSetupRequired: true}, false, false, false},
		{"api key of a password-less human", &models.Identity{Sub: human, Cred: apiKey, PasswordSetupRequired: true}, false, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checked := false
			gate := passwordSetupGate(func(_ context.Context, id uuid.UUID) (bool, error) {
				checked = true
				if id != tc.ident.Sub.ID {
					t.Fatalf("checked %s, want %s", id, tc.ident.Sub.ID)
				}
				return tc.hasNow, nil
			})
			reached := false
			h := gate(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				reached = true
				w.WriteHeader(http.StatusNoContent)
			}))
			req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/x", nil)
			if tc.ident != nil {
				req = req.WithContext(models.WithIdentity(req.Context(), tc.ident))
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if checked != tc.wantCheck {
				t.Fatalf("re-checked the actor = %v, want %v (only flagged human tokens hit the database)", checked, tc.wantCheck)
			}
			if tc.wantBlock {
				if reached || rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "password-setup-required") {
					t.Fatalf("want 403 password-setup-required, got %d %s", rec.Code, rec.Body.String())
				}
				return
			}
			if !reached {
				t.Fatalf("want the route reached, got %d %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestGatePasswordSetupSkipsOnlyTheAllowlist(t *testing.T) {
	marker := func(next http.Handler) http.Handler { return next }
	chains := map[string][]func(http.Handler) http.Handler{}
	for _, id := range append([]string{"listMyNotifications", "listLinkedIdentities"}, passwordSetupAllowlist...) {
		chains[openapispec.GeneratedID(id)] = []func(http.Handler) http.Handler{marker}
	}
	err := gatePasswordSetup(chains, func(context.Context, uuid.UUID) (bool, error) { return true, nil })
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range passwordSetupAllowlist {
		if n := len(chains[openapispec.GeneratedID(id)]); n != 1 {
			t.Fatalf("%s is allowlisted but got the gate (%d middlewares)", id, n)
		}
	}
	for _, id := range []string{"listMyNotifications", "listLinkedIdentities"} {
		if n := len(chains[openapispec.GeneratedID(id)]); n != 2 {
			t.Fatalf("%s must be gated (%d middlewares)", id, n)
		}
	}

	delete(chains, openapispec.GeneratedID("postSetPassword"))
	if gatePasswordSetup(chains, nil) == nil {
		t.Fatal("a missing allowlisted operation must fail boot")
	}
}
