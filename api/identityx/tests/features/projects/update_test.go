package projects_test

import (
	"net/http"
	"testing"

	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
)

// A field left out stays, and null clears the ones a project can go without.
func TestUpdateProjectClearsWithNullRealDB(t *testing.T) {
	f := api.New(t)
	owner, token := f.SignUp(t, "owner@example.com")
	f.GiveProject(t, owner)
	patch := func(body string) models.Project {
		t.Helper()
		return api.DecodeAs[models.Project](t, f.Do(t, http.MethodPatch, f.Path(""), token, body), http.StatusOK)
	}
	patch(`{"description":" Sells tickets. ","logo_url":"https://cdn.example.com/a.png"}`)
	kept := patch(`{"name":"Renamed"}`)
	if kept.Name != "Renamed" || kept.Description != "Sells tickets." || kept.LogoURL == nil {
		t.Errorf("left out: %+v", kept)
	}
	cleared := patch(`{"description":null,"logo_url":null}`)
	if cleared.Name != "Renamed" || cleared.Description != "" || cleared.LogoURL != nil {
		t.Errorf("sent as null: %+v", cleared)
	}
}
