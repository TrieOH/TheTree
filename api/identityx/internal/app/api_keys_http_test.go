package app

import (
	"net/http"
	"testing"

	"IdentityX/models"
)

// The routes let a project's service in, and take a user's key only where a
// user may do something with it. The rules themselves are the oracle's.
func TestAPIKeyRoutesRealDB(t *testing.T) {
	f := newUnifiedFixture(t)
	owner, ownerToken := f.signUp(t, "owner@example.com")
	f.giveProject(t, owner)
	f.register(t, "maria@example.com", legalTestPassword, &f.project.ID)
	maria := f.actorByEmail(t, "maria@example.com", &f.project.ID)
	project := "/projects/" + f.project.ID.String()
	server := f.apiKey(t, ownerToken, f.project.ID)
	with := func(key, method, path, body string, status int, want string) {
		t.Helper()
		wantProblem(t, f.do(t, method, path, "", body, "X-API-KEY", key), status, want)
	}

	made := decodeAs[models.CreateAPIKeyResponse](t, f.do(t, http.MethodPost, project+"/api_keys", "",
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

	with(server, http.MethodPost, f.userBan(maria.ID), banBody, http.StatusCreated, "")
	with(hers, http.MethodGet, "/auth/introspect", "", http.StatusUnauthorized, "invalid-api-key")
	with(server, http.MethodDelete, f.userBan(maria.ID), "", http.StatusNoContent, "")
	with(hers, http.MethodGet, "/auth/introspect", "", http.StatusOK, "")

	// The service's key leaked.
	keyID := f.scalar(t, `SELECT created_with::text FROM api_keys WHERE id = $1`, made.Key.ID)
	f.want(t, http.MethodDelete, project+"/api_keys/"+keyID+"?revoke_made=true", ownerToken, "", http.StatusNoContent, "")
	with(hers, http.MethodGet, "/auth/introspect", "", http.StatusUnauthorized, "invalid-api-key")
}
