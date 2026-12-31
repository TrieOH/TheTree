package responses_test

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
	"uuid"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

func TestFindingResponses(t *testing.T) {
	w := api.New(t)
	form := w.Form(
		api.Object{"key": "name"},
		api.Object{"key": "age", "type": "integer"},
		api.Object{"key": "likes", "type": "select", "select": api.Object{"multiple": true, "display": "list", "options": []api.Object{{"id": "ai", "label": "AI"}, {"id": "web", "label": "Web"}}}},
	)
	q := w.Answerable(form).Pages[0].Questions
	name, age, likes := q[0].ID.String(), q[1].ID.String(), q[2].ID.String()
	ana, bia := uuid.NewV7(), uuid.NewV7()
	first := w.CallAs(ana, "POST", form+"/responses", api.Object{"answers": api.Object{name: "Ana", age: 20, likes: []string{"ai", "web"}}}).ID()
	second := w.CallAs(bia, "POST", form+"/responses", api.Object{"email": "Typed@People.test", "answers": api.Object{name: "Bia", likes: []string{"web"}}}).ID()
	w.Call("PUT", form+"/responses/"+first+"/tags", api.Object{"tags": []api.Object{{"external_id": "act-7", "name": "Go"}}}).Is(http.StatusOK)

	find := func(filter ...string) (ids []string) {
		t.Helper()
		query := url.Values{}
		for i := 0; i < len(filter); i += 2 {
			query.Set(filter[i], filter[i+1])
		}
		var page models.ResponsePage
		w.Call("GET", form+"/responses?"+query.Encode(), nil).Into(http.StatusOK, &page)
		for i := range page.Items {
			ids = append(ids, page.Items[i].ID.String())
		}
		return ids
	}
	for _, c := range []struct {
		filter []string
		want   []string
	}{
		{nil, []string{second, first}},
		{[]string{"external_tag_id", "act-7"}, []string{first}},
		{[]string{"external_tag_id", "act-8"}, nil},
		{[]string{"respondent_id", bia.String()}, []string{second}},
		{[]string{"email", "typed@people.test"}, []string{second}},
		{[]string{"email", api.AddressOf(ana)}, []string{first}},
		{[]string{"question_id", age}, []string{first}},
		{[]string{"question_id", age, "answer", "20"}, []string{first}},
		{[]string{"question_id", name, "answer", "Bia"}, []string{second}},
		{[]string{"question_id", likes, "answer", "web"}, []string{second, first}},
		{[]string{"question_id", likes, "answer", "ai"}, []string{first}},
		{[]string{"question_id", likes, "answer", "ai", "respondent_id", bia.String()}, nil},
		{[]string{"since", "2100-01-01T00:00:00Z"}, nil},
		{[]string{"until", "2100-01-01T00:00:00Z"}, []string{second, first}},
	} {
		if got := find(c.filter...); !slices.Equal(got, c.want) {
			t.Errorf("%v = %v, want %v", c.filter, got, c.want)
		}
	}
	w.Call("GET", form+"/responses?answer=x", nil).Problem(http.StatusBadRequest, "validation")

	// The next page goes on where the first one stopped.
	var page models.ResponsePage
	w.Call("GET", form+"/responses?limit=1", nil).Into(http.StatusOK, &page)
	if page.NextCursor == nil || !slices.Equal(find("cursor", page.NextCursor.String()), []string{first}) {
		t.Errorf("page = %+v", page)
	}
}

func TestReadingAResponse(t *testing.T) {
	w := api.New(t)
	form := w.Form(api.Object{"key": "name"})
	response := form + "/responses/" + w.Anyone("POST", form+"/responses", api.Object{"answers": api.Object{}}).ID()
	w.Publish(form, api.Object{"title": "Page", "questions": api.Questions(api.Object{"key": "other"})})

	var full models.ResponseInFull
	w.CallAs(w.Joined(form, models.RoleMember), "GET", response, nil).Into(http.StatusOK, &full)
	if full.Version != 1 || full.Asked.Pages[0].Questions[0].Key != "name" {
		t.Errorf("full = %+v, want what the first version asked", full)
	}
	w.CallAs(uuid.NewV7(), "GET", response, nil).Is(http.StatusNotFound)
	w.Anyone("GET", response, nil).Is(http.StatusUnauthorized)
}

func TestCorrectingAResponse(t *testing.T) {
	w := api.New(t)
	form := w.Form(api.Object{"key": "name", "required": true})
	name := w.Answerable(form).Pages[0].Questions[0].ID
	answers := func(value string) api.Object { return api.Object{"answers": api.Object{name.String(): value}} }
	var sent models.SentResponse
	w.Anyone("POST", form+"/responses", answers("Ana")).Into(http.StatusCreated, &sent)
	response := form + "/responses/" + sent.ID.String()

	w.CallAs(w.Joined(form, models.RoleMember), "PUT", response+"/answers", answers("Bia")).Is(http.StatusForbidden)
	w.Call("PUT", response+"/answers", answers(" ")).Problem(http.StatusBadRequest, "validation")
	w.Call("PUT", response+"/answers", answers(" Ana ")).Is(http.StatusOK) // it changes nothing
	admin := w.Joined(form, models.RoleAdmin)
	var corrected models.ReceivedResponse
	w.CallAs(admin, "PUT", response+"/answers", answers("Ana Maria")).Into(http.StatusOK, &corrected)
	if string(corrected.Answers[name]) != `"Ana Maria"` || corrected.CorrectedAt == nil || corrected.EditedAt != nil {
		t.Errorf("corrected = %+v", corrected)
	}
	var kept struct{ Items []models.Correction }
	w.Call("GET", response+"/corrections", nil).Into(http.StatusOK, &kept)
	if len(kept.Items) != 1 || kept.Items[0].CorrectedBy != admin || string(kept.Items[0].Before[name]) != `"Ana"` {
		t.Errorf("corrections = %+v, want what it said before", kept.Items)
	}
	var mine models.MyResponse
	w.Send("GET", form+"/my-response", nil, http.Header{"X-Response-Token": {sent.Token}}).Into(http.StatusOK, &mine)
	if mine.CorrectedAt == nil {
		t.Error("whoever answered isn't told")
	}

	// The audit log says who, and never what.
	entry := api.Entry(t, w.AuditLog(w.Owner, form+"/audit-log"), models.AuditResponseCorrected)
	if entry.ActorID == nil || *entry.ActorID != admin || entry.Before != nil || entry.After != nil {
		t.Errorf("entry = %+v", entry)
	}
}

func TestDeletingAResponse(t *testing.T) {
	w := api.New(t)
	form := w.Form(api.Object{"key": "name"})
	w.Call("PUT", form+"/settings", api.Object{"audience": "signed_in", "once": true}).Is(http.StatusOK)
	ana, send := uuid.NewV7(), api.Object{"answers": api.Object{}}
	response := form + "/responses/" + w.CallAs(ana, "POST", form+"/responses", send).ID()
	w.CallAs(ana, "POST", form+"/responses", send).Problem(http.StatusConflict, "already-answered")

	w.CallAs(w.Joined(form, models.RoleMember), "DELETE", response, nil).Is(http.StatusForbidden)
	w.Call("DELETE", response, nil).Is(http.StatusNoContent)
	w.Call("GET", response, nil).Is(http.StatusNotFound)
	w.Call("DELETE", response, nil).Is(http.StatusNotFound)
	w.CallAs(ana, "POST", form+"/responses", send).Is(http.StatusCreated)
	api.Entry(t, w.AuditLog(w.Owner, form+"/audit-log"), models.AuditResponseDeleted)
}
