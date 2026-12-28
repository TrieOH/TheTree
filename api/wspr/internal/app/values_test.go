package app_test

import (
	"net/http"
	"testing"

	"wspr/internal/testsetup/api"
	"wspr/models"

	"github.com/stretchr/testify/require"
)

// What people send is cleaned and checked by its type, in every route.
func TestValuesOverHTTP(t *testing.T) {
	a := api.New(t)
	token := a.Login()
	var session models.Session
	a.Call("", http.MethodPost, "/admin/login", map[string]string{"email": "  SOPHIA@example.com ", "password": api.AdminPassword}).
		Into(http.StatusOK, &session)
	a.Call("", http.MethodPost, "/admin/login", map[string]string{"email": "nope", "password": api.AdminPassword}).
		Problem(http.StatusBadRequest, "validation")

	for _, slug := range []string{"My App", "a", "", "a/b"} {
		bad := a.Call(token, http.MethodPost, "/projects", map[string]string{"slug": slug})
		bad.Problem(http.StatusBadRequest, "validation")
		require.Contains(t, string(bad.Body), `"field":"slug"`)
	}
	a.Call(token, http.MethodPost, "/projects", map[string]string{"slug": "my-app"}).Into(http.StatusCreated, &models.Project{})
}
