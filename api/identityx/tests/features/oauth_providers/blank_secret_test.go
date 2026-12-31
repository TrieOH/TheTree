package oauth_providers_test

import (
	"net/http"
	"strings"
	"testing"
	"uuid"

	"IdentityX/internal/testsetup/api"
)

// TestOAuthProviderBlankCredentialsAreRefused pins that a blank credential
// never reaches the operation: on an update it would replace the stored
// secret with an empty one and break the project's logins. Whoever
// asks here has no say in any project, so a body that got through would be
// refused for that.
func TestOAuthProviderBlankCredentialsAreRefused(t *testing.T) {
	f := api.New(t)
	somebody := f.Person("somebody@example.com")
	update := "/oauth-providers/" + uuid.New().String()
	create := "/projects/" + uuid.New().String() + "/oauth-providers"

	for _, tc := range []struct{ name, method, path, field, body string }{
		{"update secret", http.MethodPatch, update, "client_secret", `{"client_id":"id","client_secret":""}`},
		{"update client ID", http.MethodPatch, update, "client_id", `{"client_id":""}`},
		{"update callback", http.MethodPatch, update, "callback_url", `{"callback_url":""}`},
		{"create secret", http.MethodPost, create, "client_secret", `{"provider":"google","client_id":"id","client_secret":"","callback_url":"https://app.test/cb"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			answer := somebody.Call(tc.method, tc.path, tc.body)
			answer.Is(http.StatusBadRequest)
			if !strings.Contains(string(answer.Body), tc.field) {
				t.Fatalf("want the answer to name %s, got %s", tc.field, answer.Body)
			}
		})
	}
}
