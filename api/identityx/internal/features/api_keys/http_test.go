package api_keys_test

import (
	"net/http"
	"testing"

	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
)

// The routes let a project's service in, and take a user's key only where a
// user may do something with it. The rules themselves are the oracle's.
func TestAPIKeyRoutesRealDB(t *testing.T) {
	f := api.New(t)
	owner, ownerToken := f.SignUp(t, "owner@example.com")
	f.GiveProject(t, owner)
	f.Register(t, "maria@example.com", api.Password, &f.App.ID)
	maria := f.ActorByEmail(t, "maria@example.com", &f.App.ID)
	project := "/projects/" + f.App.ID.String()
	server := f.APIKey(t, ownerToken, f.App.ID)
	with := func(key, method, path, body string, status int, want string) {
		t.Helper()
		api.WantProblem(t, f.Do(t, method, path, "", body, "X-API-KEY", key), status, want)
	}

	made := api.DecodeAs[models.CreateAPIKeyResponse](t, f.Do(t, http.MethodPost, project+"/api_keys", "",
		`{"subject_id":"`+maria.ID.String()+`","name":"script","env":"live"}`, "X-API-KEY", server), http.StatusCreated)
	hers := made.RawKey
	with(server, http.MethodGet, project+"/api_keys?subject_id="+maria.ID.String(), "", http.StatusOK, made.Key.ID.String())
	with(hers, http.MethodGet, "/auth/introspect", "", http.StatusOK, maria.ID.String())
	for path, method := range map[string]string{
		"/me/export":            http.MethodGet,
		"/me/notifications":     http.MethodGet,
		"/auth/identities":      http.MethodGet,
		"/auth/change-password": http.MethodPost,
		"/auth/change-email":    http.MethodPost,
		"/auth/deactivate":      http.MethodPost,
		"/auth/logout-all":      http.MethodPost,
	} {
		with(hers, method, path, `{}`, http.StatusUnauthorized, "")
	}
	with(hers, http.MethodGet, project+"/actors", "", http.StatusForbidden, "insufficient-role")
	with(hers, http.MethodGet, project+"/api_keys", "", http.StatusForbidden, "insufficient-role")

	with(server, http.MethodPost, f.UserBan(maria.ID), api.BanBody, http.StatusCreated, "")
	with(hers, http.MethodGet, "/auth/introspect", "", http.StatusUnauthorized, "invalid-api-key")
	with(server, http.MethodDelete, f.UserBan(maria.ID), "", http.StatusNoContent, "")
	with(hers, http.MethodGet, "/auth/introspect", "", http.StatusOK, "")

	// The service's key leaked.
	keyID := f.Scalar(t, `SELECT created_with::text FROM api_keys WHERE id = $1`, made.Key.ID)
	f.Want(t, http.MethodDelete, project+"/api_keys/"+keyID+"?revoke_made=true", ownerToken, "", http.StatusNoContent, "")
	with(hers, http.MethodGet, "/auth/introspect", "", http.StatusUnauthorized, "invalid-api-key")
}
