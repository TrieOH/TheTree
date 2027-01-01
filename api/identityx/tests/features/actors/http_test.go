package actors_test

import (
	"net/http"
	"testing"

	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
)

// A project's users see only themselves. Its servers see all of them, and
// nobody else.
func TestReadingAProjectsUsers(t *testing.T) {
	f := api.New(t)
	ana, bia := f.User(f.App.ID, "ana@example.com"), f.User(f.App.ID, "bia@example.com")
	someone := f.Person("someone@example.com")
	server := f.WithKey(f.APIKey(t, f.AppOwner().Token, f.App.ID))

	ana.Call(http.MethodGet, f.Path("/actors"), nil).Problem(http.StatusForbidden, "insufficient-role")
	if got := ana.Call(http.MethodGet, f.Path("/actors/"+ana.ID.String()), nil).Read[models.Actor](http.StatusOK); got.ID != ana.ID {
		t.Errorf("ana read %+v, want herself", got)
	}
	ana.Call(http.MethodGet, f.Path("/actors/"+bia.ID.String()), nil).Problem(http.StatusForbidden, "insufficient-role")

	humans := map[string]bool{}
	for _, a := range server.Call(http.MethodGet, f.Path("/actors"), nil).Read[struct{ Items []models.Actor }](http.StatusOK).Items {
		if a.Type == models.HumanActorType {
			humans[*a.Email] = true
		}
	}
	if len(humans) != 2 || !humans["ana@example.com"] || !humans["bia@example.com"] {
		t.Errorf("a server listed %v, want ana and bia", humans)
	}
	server.Call(http.MethodGet, f.Path("/actors/"+bia.ID.String()), nil).Is(http.StatusOK)
	server.Call(http.MethodGet, f.Path("/actors/"+someone.ID.String()), nil).Problem(http.StatusNotFound, "not-found")
}
