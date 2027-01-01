package tags_test

import (
	"net/http"
	"slices"
	"testing"
	"uuid"

	"Informd/internal/testsetup/api"
	"Informd/models"

	"github.com/TrieOH/TheTree/sdk/go/IdentityX/idxtest"
)

func names(form models.Form) (out []string) {
	for _, tag := range form.Tags {
		out = append(out, tag.Name)
	}
	return out
}

// What Univents does: a group for each event, and a tag for each edition.
func TestFormsOfAnEdition(t *testing.T) {
	w := api.New(t)
	namespace := w.Call("POST", "/namespaces", api.Object{"name": "UENF"}).ID()
	group := func(name string) string {
		return w.Call("POST", "/namespaces/"+namespace+"/groups", api.Object{"name": name}).ID()
	}
	secomp, seeng := group("SECOMP"), group("SEENG")
	y2026, workshop := api.Object{"external_id": "ed-1", "name": "2026"}, api.Object{"external_id": "act-7", "name": "Go workshop"}
	form := func(group, title string, tags ...api.Object) models.Form {
		id := w.Call("POST", "/forms", api.Object{"title": title, "group_id": group}).ID()
		w.Save("/forms/"+id, api.Object{"title": "Page", "questions": api.Questions(api.Object{"key": "name"})})
		var got models.Form
		w.Call("PUT", "/forms/"+id+"/tags", api.Object{"tags": tags}).Into(http.StatusOK, &got)
		return got
	}
	list := func(query string) []models.Form {
		t.Helper()
		var got struct{ Items []models.Form }
		w.Call("GET", "/forms?"+query, nil).Into(http.StatusOK, &got)
		return got.Items
	}

	signUp := form(secomp, "Sign-up", y2026)
	cpf := form(secomp, "CPF", y2026, workshop)
	other := form(seeng, "Sign-up", y2026)
	if signUp.Tags[0].ID != cpf.Tags[0].ID || signUp.Tags[0].ID == other.Tags[0].ID {
		t.Error("a tag is shared in its group, and only there")
	}
	if got := list("group_id=" + secomp + "&external_tag_id=ed-1"); len(got) != 2 || !slices.Equal(names(got[0]), []string{"2026", "Go workshop"}) {
		t.Errorf("forms of the edition = %+v", got)
	}
	if got := list("group_id=" + secomp + "&external_tag_id=act-7"); len(got) != 1 || got[0].ID != cpf.ID {
		t.Errorf("forms of the workshop = %+v", got)
	}

	// The next edition starts with the same forms.
	next := api.Object{"from_tag_id": signUp.Tags[0].ID, "to": api.Object{"external_id": "ed-2", "name": "2027"}}
	var copies struct{ Items []models.Form }
	w.Call("POST", "/groups/"+secomp+"/duplicate-forms", next).Into(http.StatusCreated, &copies)
	if len(copies.Items) != 2 || len(list("group_id="+secomp+"&external_tag_id=ed-2")) != 2 || len(list("group_id="+secomp+"&external_tag_id=ed-1")) != 2 {
		t.Fatalf("copies = %+v", copies.Items)
	}
	for _, c := range copies.Items {
		if c.Status != models.FormStatusDraft || slices.Contains(names(c), "2026") || (c.Title == "CPF") != slices.Contains(names(c), "Go workshop") {
			t.Errorf("copy = %+v", c)
		}
		w.Call("POST", "/forms/"+c.ID.String()+"/publish", nil).Is(http.StatusOK) // it has the questions
	}
	next["from_tag_id"] = uuid.NewV7()
	w.Call("POST", "/groups/"+secomp+"/duplicate-forms", next).Problem(http.StatusConflict, "no-forms-with-tag")

	// The app renames the edition: every form of it shows the new name.
	y2026["name"] = "2026.1"
	form(secomp, "Feedback", y2026)
	if got := list("tag_id=" + signUp.Tags[0].ID.String() + "&group_id=" + secomp); len(got) != 3 || names(got[2])[0] != "2026.1" {
		t.Errorf("after renaming = %+v", got)
	}

	// A form that moves keeps its tags, as the new place's.
	var moved models.Form
	w.Call("POST", "/forms/"+cpf.ID.String()+"/move", api.Object{"group_id": seeng}).Into(http.StatusOK, &moved)
	if len(moved.Tags) != 2 || moved.Tags[0].ID != other.Tags[0].ID {
		t.Errorf("moved = %+v", moved.Tags)
	}
}

func TestWhoManagesTags(t *testing.T) {
	w := api.New(t)
	form := "/forms/" + w.Call("POST", "/forms", api.Object{"title": "Mine"}).ID()
	member, stranger := w.Joined(form, "member"), w.Person()
	set := func(who *idxtest.Person, tags ...api.Object) api.Answer {
		return w.CallAs(who, "PUT", form+"/tags", api.Object{"tags": tags})
	}
	set(member, api.Object{"name": "a"}).Is(http.StatusForbidden)
	set(w.Owner, api.Object{}).Problem(http.StatusBadRequest, "validation")
	var got models.Form
	set(w.Owner, api.Object{"name": "a"}, api.Object{"name": "b"}).Into(http.StatusOK, &got)
	tag := "/tags/" + got.Tags[0].ID.String()
	w.CallAs(stranger, "PATCH", tag, api.Object{"name": "c"}).Is(http.StatusNotFound)
	w.Call("PATCH", tag, api.Object{"name": "b"}).Problem(http.StatusConflict, "tag-taken")
	w.Call("PATCH", tag, api.Object{"name": "c"}).Is(http.StatusOK)
	w.Call("DELETE", tag, nil).Is(http.StatusNoContent)
	w.Call("GET", form, nil).Into(http.StatusOK, &got)
	if !slices.Equal(names(got), []string{"b"}) {
		t.Errorf("tags = %v, want only b", names(got))
	}
}

// One feedback form for every activity: each response says which one.
func TestTagsOnResponses(t *testing.T) {
	w := api.New(t)
	namespace := w.Call("POST", "/namespaces", api.Object{"name": "UENF"}).ID()
	from := w.Call("POST", "/namespaces/"+namespace+"/groups", api.Object{"name": "SECOMP"}).ID()
	to := w.Call("POST", "/namespaces/"+namespace+"/groups", api.Object{"name": "SEENG"}).ID()
	form := "/forms/" + w.Call("POST", "/forms", api.Object{"title": "Feedback", "group_id": from}).ID()
	w.Publish(form, api.Object{"title": "Page", "questions": api.Questions(api.Object{"key": "name"})})
	response := form + "/responses/" + w.Anyone("POST", form+"/responses", api.Object{"answers": api.Object{}}).ID()

	workshop := api.Object{"external_id": "act-7", "name": "Go workshop"}
	set := api.Object{"tags": []api.Object{workshop, workshop, {"name": "Read"}}}
	w.CallAs(w.Joined(form, "member"), "PUT", response+"/tags", set).Is(http.StatusForbidden)
	w.CallAs(w.Person(), "PUT", response+"/tags", set).Is(http.StatusNotFound)
	w.Call("PUT", w.Form(api.Object{"key": "other"})+"/responses/"+response[len(form+"/responses/"):]+"/tags", set).Is(http.StatusNotFound)
	var tagged models.ReceivedResponse
	w.Call("PUT", response+"/tags", set).Into(http.StatusOK, &tagged)
	if len(tagged.Tags) != 2 {
		t.Fatalf("tags = %+v, want the workshop once and Read", tagged.Tags)
	}

	// They move with the form, as the new place's.
	w.Call("POST", form+"/move", api.Object{"group_id": to}).Is(http.StatusOK)
	var page models.ResponsePage
	w.Call("GET", form+"/responses", nil).Into(http.StatusOK, &page)
	moved := page.Items[0].Tags
	if len(moved) != 2 || moved[0].Name != "Go workshop" || moved[0].GroupID == nil || moved[0].GroupID.String() != to {
		t.Errorf("after moving = %+v", moved)
	}
}
