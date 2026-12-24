package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"
)

// TestOAuthProviderBlankCredentialsAreRefused pins that a blank credential
// never reaches the operation: on an update it would replace the stored
// secret with an empty one and break the project's logins. The router has
// no operations behind it, so a body that got through would panic.
func TestOAuthProviderBlankCredentialsAreRefused(t *testing.T) {
	r := schemaTestRouter(t)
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
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("want 400, got %d %s", rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tc.field) {
				t.Fatalf("want the answer to name %s, got %s", tc.field, rec.Body.String())
			}
		})
	}
}
