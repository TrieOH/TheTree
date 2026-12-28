package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/models"
)

const BanBody = `{"reason":"Broke the rules."}`

// PlatformAdmin makes an account with a platform role.
func (f *API) PlatformAdmin(t *testing.T, email string, role models.PlatformRole) (*models.Actor, string) {
	t.Helper()
	actor, token := f.SignUp(t, email)
	_, err := f.DB.GivePlatformRole(t.Context(), db.GivePlatformRoleParams{ActorID: actor.ID, Role: role})
	Must(t, "role", err)
	return actor, token
}

func (f *API) Want(t *testing.T, method, path, bearer, body string, status int, contains string) *httptest.ResponseRecorder {
	t.Helper()
	rec := f.Do(t, method, path, bearer, body)
	if rec.Code != status || !strings.Contains(rec.Body.String(), contains) {
		t.Fatalf("%s %s: want %d %q, got %d: %s", method, path, status, contains, rec.Code, rec.Body.String())
	}
	return rec
}

func (f *API) UserBan(id uuid.UUID) string {
	return "/projects/" + f.App.ID.String() + "/actors/" + id.String() + "/ban"
}

// Service is a new service of the project.
func (f *API) Service(t *testing.T, projectID uuid.UUID) *models.Actor {
	t.Helper()
	service, err := f.DB.RegisterActor(t.Context(), db.RegisterActorParams{
		ProjectID: &projectID, AuthMethod: models.APIKeyAuthMethod, Type: models.ServiceActorType,
	})
	Must(t, "service", err)
	return service
}

// APIKey is a key of a new service of the project, made by token's person.
func (f *API) APIKey(t *testing.T, token string, projectID uuid.UUID) string {
	t.Helper()
	rec := f.Do(t, http.MethodPost, "/projects/"+projectID.String()+"/api_keys", token,
		`{"subject_id":"`+f.Service(t, projectID).ID.String()+`","name":"server","env":"live"}`)
	return DecodeAs[struct {
		RawKey string `json:"raw_key"`
	}](t, rec, http.StatusCreated).RawKey
}

func (f *API) AuditLog(t *testing.T, path, bearer string) models.AuditEntryList {
	t.Helper()
	rec := f.Do(t, http.MethodGet, path, bearer, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body.String())
	}
	var out models.AuditEntryList
	Must(t, "decode audit log", json.Unmarshal(rec.Body.Bytes(), &out))
	return out
}
