package members_test

import (
	"net/http"
	"testing"

	"Informd/internal/testsetup/api"
	"Informd/models"

	"github.com/TrieOH/TheTree/sdk/go/IdentityX/idxtest"
)

// The four places work the same.
func TestMembersEverywhere(t *testing.T) {
	w := api.New(t)
	namespace := w.Call("POST", "/namespaces", api.Object{"name": "Main"}).ID()
	for _, place := range []string{
		"/organizations/" + w.Call("POST", "/organizations", api.Object{"name": "TrieOH"}).ID(),
		"/namespaces/" + namespace,
		"/groups/" + w.Call("POST", "/namespaces/"+namespace+"/groups", api.Object{"name": "SECOMP"}).ID(),
		"/forms/" + w.Call("POST", "/forms", api.Object{"title": "Feedback"}).ID(),
	} {
		t.Run(place, func(t *testing.T) {
			admin, other, member, stranger := w.Joined(place, "admin"), w.Joined(place, "admin"), w.Joined(place, "member"), w.Person()
			role := func(who, of *idxtest.Person, to string) api.Answer {
				return w.CallAs(who, "PATCH", place+"/members/"+of.ID.String(), api.Object{"role": to})
			}
			remove := func(who, of *idxtest.Person) api.Answer {
				return w.CallAs(who, "DELETE", place+"/members/"+of.ID.String(), nil)
			}

			w.CallAs(stranger, "GET", place+"/members", nil).Is(http.StatusNotFound)
			w.CallAs(member, "GET", place+"/members", nil).Is(http.StatusOK)
			role(member, admin, "member").Is(http.StatusForbidden)
			role(admin, member, "admin").Is(http.StatusOK)
			role(admin, member, "member").Is(http.StatusForbidden) // an admin now: only the owner changes one
			role(w.Owner, member, "member").Is(http.StatusOK)
			role(w.Owner, member, "owner").Problem(http.StatusBadRequest, "validation")
			role(w.Owner, stranger, "member").Is(http.StatusNotFound)

			remove(admin, other).Is(http.StatusForbidden)
			remove(w.Owner, other).Is(http.StatusNoContent)
			remove(member, member).Is(http.StatusNoContent) // leaving
			w.CallAs(member, "GET", place+"/members", nil).Is(http.StatusNotFound)

			log := w.AuditLog(w.Owner, place+"/audit-log")
			if e := api.Entry(t, log, models.AuditMemberRemoved); *e.ActorID != member.ID || *e.TargetID != member.ID {
				t.Errorf("leaving = %+v", e)
			}
		})
	}
	w.Call("DELETE", "/namespaces/"+namespace+"/members/"+w.Owner.ID.String(), nil).Problem(http.StatusConflict, "owner-stays")
}

// Access goes down, never up or sideways.
func TestAccessGoesDown(t *testing.T) {
	w := api.New(t)
	org := "/organizations/" + w.Call("POST", "/organizations", api.Object{"name": "Univents"}).ID()
	uenf := w.Call("POST", "/namespaces", api.Object{"name": "UENF", "organization_id": org[len("/organizations/"):]}).ID()
	secomp := w.Call("POST", "/namespaces/"+uenf+"/groups", api.Object{"name": "SECOMP"}).ID()
	seeng := w.Call("POST", "/namespaces/"+uenf+"/groups", api.Object{"name": "SEENG"}).ID()
	form := "/forms/" + w.Call("POST", "/forms", api.Object{"title": "Feedback", "group_id": secomp}).ID()
	w.Publish(form, api.Object{"title": "One", "questions": api.Questions(api.Object{"key": "name"})})
	places := []string{org, "/namespaces/" + uenf, "/groups/" + secomp, form, "/groups/" + seeng}

	for _, who := range []struct {
		at    string
		role  models.Role
		sees  []bool // one for each of the places
		opens int
	}{
		{org, "admin", []bool{true, true, true, true, true}, http.StatusOK},
		{org, "member", []bool{true, false, false, false, false}, http.StatusNotFound},
		{"/namespaces/" + uenf, "member", []bool{false, true, true, true, true}, http.StatusForbidden},
		{"/groups/" + secomp, "admin", []bool{false, false, true, true, false}, http.StatusOK},
		{form, "admin", []bool{false, false, false, true, false}, http.StatusOK},
	} {
		person := w.Joined(who.at, who.role)
		for i, place := range places {
			want := http.StatusNotFound
			if who.sees[i] {
				want = http.StatusOK
			}
			if got := w.CallAs(person, "GET", place+"/members", nil).Status; got != want {
				t.Errorf("the %s of %s gets %d for %s, want %d", who.role, who.at, got, place, want)
			}
		}
		w.CallAs(person, "POST", form+"/close", nil).Is(who.opens)
		if who.opens == http.StatusOK {
			w.CallAs(person, "POST", form+"/open", nil).Is(http.StatusOK)
		}
	}
}

func TestMemberships(t *testing.T) {
	w := api.New(t)
	namespace := w.Call("POST", "/namespaces", api.Object{"name": "Main"}).ID()
	form := w.Call("POST", "/forms", api.Object{"title": "Feedback"}).ID()
	person := w.Joined("/forms/"+form, "admin")
	w.Join("/namespaces/"+namespace, person, "member")

	var mine struct{ Items []models.Membership }
	w.CallAs(person, "GET", "/me/memberships", nil).Into(http.StatusOK, &mine)
	if len(mine.Items) != 2 || mine.Items[0].Name != "Main" || mine.Items[1].FormID.String() != form || mine.Items[1].Role != models.RoleAdmin {
		t.Errorf("memberships = %+v", mine.Items)
	}
}
