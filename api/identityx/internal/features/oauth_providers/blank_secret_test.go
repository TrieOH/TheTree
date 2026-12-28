package oauth_providers_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"IdentityX/internal/testsetup"
	"IdentityX/internal/testsetup/api"
)

// TestOAuthProviderBlankCredentialsAreRefused pins that a blank credential
// never reaches the operation: on an update it would replace the stored
// secret with an empty one and break the project's logins. Whoever
// asks here has no say in any project, so a body that got through would be
// refused for that.
func TestOAuthProviderBlankCredentialsAreRefused(t *testing.T) {
	f := api.New(t)
	token := f.Token(t, f.Actor("somebody@example.com", testsetup.WithHash("h")))
	update := "/oauth-providers/" + uuid.New().String()
	create := "/projects/" + uuid.New().String() + "/oauth-providers"

	for _, tc := range []struct{ name, method, path, field, body string }{
		{"update secret", http.MethodPatch, update, "client_secret", `{"client_id":"id","client_secret":""}`},
		{"update client ID", http.MethodPatch, update, "client_id", `{"client_id":""}`},
		{"update callback", http.MethodPatch, update, "callback_url", `{"callback_url":""}`},
		{"create secret", http.MethodPost, create, "client_secret", `{"provider":"google","client_id":"id","client_secret":"","callback_url":"https://app.test/cb"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			f.Handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("want 400, got %d %s", rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tc.field) {
				t.Fatalf("want the answer to name %s, got %s", tc.field, rec.Body.String())
			}
		})
	}
}
