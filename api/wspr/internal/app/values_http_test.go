package app

import (
	"net/http"
	"testing"

	"wspr/models"

	"github.com/stretchr/testify/require"
)

// What people send is cleaned and checked by its type, in every route.
func TestValuesOverHTTP(t *testing.T) {
	a := newAPI(t)
	token := a.login()
	var session models.Session
	a.call("", http.MethodPost, "/admin/login", map[string]string{"email": "  SOPHIA@example.com ", "password": adminPassword}).
		into(http.StatusOK, &session)
	a.call("", http.MethodPost, "/admin/login", map[string]string{"email": "nope", "password": adminPassword}).
		problem(http.StatusBadRequest, "validation")

	for _, slug := range []string{"My App", "a", "", "a/b"} {
		bad := a.call(token, http.MethodPost, "/projects", map[string]string{"slug": slug})
		bad.problem(http.StatusBadRequest, "validation")
		require.Contains(t, string(bad.Body), `"field":"slug"`)
	}
	a.call(token, http.MethodPost, "/projects", map[string]string{"slug": "my-app"}).into(http.StatusCreated, &models.Project{})
}
