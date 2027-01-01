package projects_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"IdentityX/gen/db"
	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
)

func TestShowOnProfile(t *testing.T) {
	f := api.New(t)
	owner, token := f.SignUp(t, "maker@example.com")
	admin, adminToken := f.SignUp(t, "admin@example.com")
	handle := new("maker")
	profile := func(visibility models.ProfileVisibility) {
		t.Helper()
		_, err := f.DB.UpsertActorProfile(t.Context(), db.UpsertActorProfileParams{
			ActorID: &owner.ID, Handle: handle, Visibility: new(string(visibility)), Profile: json.RawMessage(`{}`), SchemaVersion: 1,
		})
		api.Must(t, "profile", err)
	}
	profile(models.ProfileVisibilityPublic)
	project := api.DecodeAs[models.Project](t, f.CreateProject(t, token, "shown", ""), http.StatusCreated)
	f.CreateProject(t, token, "hidden", "")
	api.Must(t, "add admin", f.DB.AddProjectMember(t.Context(), db.AddProjectMemberParams{
		ProjectID: project.ID,
		ActorID:   admin.ID,
		Role:      models.ProjectRoleAdmin,
		Metadata:  json.RawMessage(`{}`),
	}))
	path := "/projects/" + project.ID.String()
	shown := func(bearer string) *httptest.ResponseRecorder {
		return f.Do(t, http.MethodGet, "/profiles/by-handle/maker/projects", bearer, "")
	}

	api.WantProblem(t, shown(""), http.StatusOK, `"items":[]`)
	api.WantProblem(t, f.Do(t, http.MethodPatch, path, adminToken, `{"show_on_profile":true}`), http.StatusForbidden, "insufficient-role")
	api.WantProblem(t, f.Do(t, http.MethodPatch, path, adminToken, `{"description":"By an admin"}`), http.StatusOK, `"description":"By an admin"`)
	api.WantProblem(t, f.Do(t, http.MethodPatch, path, token, `{"show_on_profile":true}`), http.StatusOK, `"show_on_profile":true`)
	rec := shown("")
	api.WantProblem(t, rec, http.StatusOK, project.ID.String())
	if strings.Count(rec.Body.String(), `"brand_slug"`) != 1 {
		t.Errorf("only the project that was chosen: %s", rec.Body.String())
	}

	profile(models.ProfileVisibilityPrivate)
	api.WantProblem(t, shown(""), http.StatusNotFound, "not-found")
	api.WantProblem(t, shown(adminToken), http.StatusNotFound, "not-found")
	api.WantProblem(t, shown(token), http.StatusOK, project.ID.String())
	profile(models.ProfileVisibilityPublic)

	// An organization's project follows the organization, and moving a
	// project takes it off the profile.
	org := f.As(token).Call(http.MethodPost, "/organizations", api.Object{"name": "makerorg", "slug": "makerorg"}).Read[models.Organization](http.StatusCreated)
	api.WantProblem(t, f.Do(t, http.MethodPost, path+":transfer", token, `{"target_organization_id":"`+org.ID.String()+`"}`), http.StatusOK, `"show_on_profile":false`)
	api.WantProblem(t, shown(""), http.StatusOK, `"items":[]`)
	api.WantProblem(t, f.Do(t, http.MethodPatch, path, token, `{"show_on_profile":true}`), http.StatusBadRequest, "only a personal project")
	api.WantProblem(t, f.Do(t, http.MethodPost, path+":transfer", token, `{"target_actor_id":"`+owner.ID.String()+`"}`), http.StatusOK, `"pending_transfer":null`)
	api.WantProblem(t, shown(""), http.StatusOK, `"items":[]`)
}
