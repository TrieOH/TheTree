package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"IdentityX/internal/app/errmap"
	"IdentityX/internal/problems"
	"IdentityX/internal/testseed"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpserver"
)

// throughGate sends ident's request through the password setup gate.
func throughGate(t *testing.T, w *testseed.World, ident *models.Identity) *httptest.ResponseRecorder {
	t.Helper()
	httpserver.UseProblems(problems.Mapper(errmap.Problem), "http://identityx.test")
	ctx := t.Context()
	if ident != nil {
		ctx = models.WithIdentity(ctx, ident)
	}
	rec := httptest.NewRecorder()
	passwordSetupGate(w.DB)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/x", nil))
	return rec
}

// Only a flagged token of a human costs a query: the database here fails
// every one.
func TestPasswordSetupGatePassesOthersWithoutAQuery(t *testing.T) {
	w := testseed.Broken(t, errors.New("asked the database"))
	human, service := models.Subject{Type: models.HumanActorType}, models.Subject{Type: models.ServiceActorType}
	token, apiKey := models.Credential{Type: models.TokenCredentialType}, models.Credential{Type: models.APIKeyCredentialType}
	for name, ident := range map[string]*models.Identity{
		"public route, no caller":          nil,
		"human with a password":            {Sub: human, Cred: token, HasPassword: true},
		"service actor":                    {Sub: service, Cred: token, PasswordSetupRequired: true},
		"api key of a password-less human": {Sub: human, Cred: apiKey, PasswordSetupRequired: true},
	} {
		if rec := throughGate(t, w, ident); rec.Code != http.StatusNoContent {
			t.Errorf("%s: want the route reached, got %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if rec := throughGate(t, w, &models.Identity{Sub: human, Cred: token, PasswordSetupRequired: true}); rec.Code != http.StatusInternalServerError {
		t.Errorf("flagged human: want the actor read again, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestPasswordSetupGateReadsAFlaggedHumanAgain(t *testing.T) {
	w := testseed.New(t)
	flagged := func(actor *models.Actor) *models.Identity {
		return &models.Identity{
			Sub:                   models.Subject{ID: actor.ID, Type: models.HumanActorType},
			Cred:                  models.Credential{Type: models.TokenCredentialType},
			PasswordSetupRequired: true,
		}
	}
	rec := throughGate(t, w, flagged(w.Actor("without@trieoh.com")))
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "password-setup-required") {
		t.Errorf("still without one: want 403 password-setup-required, got %d %s", rec.Code, rec.Body.String())
	}
	rec = throughGate(t, w, flagged(w.Actor("since@trieoh.com", testseed.WithHash("hash"))))
	if rec.Code != http.StatusNoContent {
		t.Errorf("set one since: want the route reached, got %d %s", rec.Code, rec.Body.String())
	}
}

// What the gate leaves open to a human without a password, by operation.
func TestPasswordSetupGateGuardsAllButItsExceptions(t *testing.T) {
	w := testseed.New(t)
	human := w.Actor("without@trieoh.com")
	chains := guardedChains(t, guards(completedSetup(), w.DB, nil, httpserver.Authenticators{}))
	ctx := models.WithIdentity(context.Background(), &models.Identity{
		Sub:                   models.Subject{ID: human.ID, Type: models.HumanActorType},
		Cred:                  models.Credential{Type: models.TokenCredentialType},
		PasswordSetupRequired: true,
	})
	open := map[string]bool{"PostSetPassword": true, "GetIntrospect": true, "PostLogout": true, "PostLogoutAll": true, "PostRefresh": true,
		"GetMyDataExport": true, "PostDeactivate": true}
	for id, chain := range chains {
		if reached := runChain(ctx, chain); reached != open[id] {
			t.Errorf("%s: reached %v, want %v", id, reached, open[id])
		}
	}
}
