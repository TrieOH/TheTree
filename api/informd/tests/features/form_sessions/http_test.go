package form_sessions_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

func user(id string) api.Object {
	return api.Object{"id": id, "email": id + "@example.com", "name": "Ana"}
}

// What an app does to have its own page answer a form.
func TestAnsweringInsideAnApp(t *testing.T) {
	w := api.New(t)
	form, key := w.AppForm(nil, api.Object{"key": "name", "required": true}, api.Object{"key": "course"})
	w.Anyone("GET", form+"/answerable", nil).Problem(http.StatusForbidden, "app-needed")
	var full models.Draft
	w.Call("GET", form+"/draft", nil).Into(http.StatusOK, &full)
	name, course := full.Pages[0].Questions[0].ID.String(), full.Pages[0].Questions[1].ID.String()

	session, header := w.Session(key, form, api.Object{
		"user": user("42"), "answers": api.Object{name: "Ana Souza", course: "Math"}, "locked": []string{name},
		"tags": []api.Object{{"external_id": "act-7", "name": "Go workshop"}},
	})
	// A newer version doesn't change what they see.
	w.Publish(form, api.Object{"title": "Page", "questions": api.Questions(api.Object{"key": "other"})})
	var shown models.AnswerableForm
	w.Send("GET", form+"/answerable", nil, header).Into(http.StatusOK, &shown)
	if shown.Version != 1 || shown.Prepared == nil || len(shown.Prepared.Answers) != 2 || len(shown.Prepared.Locked) != 1 || shown.AlreadyAnswered {
		t.Fatalf("shown = %+v", shown)
	}

	var sent models.SentResponse
	send := func(answers api.Object) api.Answer {
		return w.Send("POST", form+"/responses", api.Object{"answers": answers}, header)
	}
	send(api.Object{name: "Someone else", course: "Physics"}).Into(http.StatusCreated, &sent)
	if string(sent.Answers[full.Pages[0].Questions[0].ID]) != `"Ana Souza"` || string(sent.Answers[full.Pages[0].Questions[1].ID]) != `"Physics"` {
		t.Errorf("answers = %v, want the locked one as it was", sent.Answers)
	}
	send(api.Object{}).Problem(http.StatusConflict, "session-used")

	var page models.ResponsePage
	w.CallKey(key, "GET", form+"/responses?external_tag_id=act-7&respondent_id=42", nil).Into(http.StatusOK, &page)
	if len(page.Items) != 1 || page.Items[0].Respondent.Kind != models.RespondentAppUser || *page.Items[0].Respondent.Name != "Ana" {
		t.Errorf("responses = %+v", page.Items)
	}
	var used models.FormSession
	w.CallKey(key, "GET", form+"/sessions/"+session.ID.String(), nil).Into(http.StatusOK, &used)
	if used.UsedAt == nil || used.ResponseID == nil || *used.ResponseID != sent.ID {
		t.Errorf("session = %+v", used)
	}
	// The same session finds the response it made.
	var mine models.MyResponse
	w.Send("GET", form+"/my-response", nil, header).Into(http.StatusOK, &mine)
	if mine.ID != sent.ID {
		t.Error("another response came back")
	}
}

// One feedback form for all the activities: once for each.
func TestOncePerPersonAndTags(t *testing.T) {
	w := api.New(t)
	form, key := w.AppForm(api.Object{"once": true, "editable": true}, api.Object{"key": "stars"})
	w.CallKey(key, "POST", form+"/sessions", api.Object{}).Problem(http.StatusBadRequest, "validation")
	about := func(who, activity string) http.Header {
		_, header := w.Session(key, form, api.Object{"user": user(who), "tags": []api.Object{{"external_id": activity, "name": activity}}})
		return header
	}
	body := api.Object{"answers": api.Object{}}
	w.Send("POST", form+"/responses", body, about("1", "go")).Is(http.StatusCreated)
	w.Send("POST", form+"/responses", body, about("1", "rust")).Is(http.StatusCreated)
	w.Send("POST", form+"/responses", body, about("2", "go")).Is(http.StatusCreated)
	again := about("1", "go")
	w.Send("POST", form+"/responses", body, again).Problem(http.StatusConflict, "already-answered")
	var shown models.AnswerableForm
	w.Send("GET", form+"/answerable", nil, again).Into(http.StatusOK, &shown)
	if !shown.AlreadyAnswered {
		t.Error("the app isn't told they answered")
	}
	w.Send("PUT", form+"/my-response", body, again).Is(http.StatusOK)
	w.Send("GET", form+"/my-response", nil, about("2", "rust")).Is(http.StatusNotFound)
	// What was saved for one isn't shown for the other.
	w.Send("PUT", form+"/unfinished", body, about("3", "go")).Is(http.StatusOK)
	w.Send("GET", form+"/unfinished", nil, about("3", "rust")).Is(http.StatusNotFound)
	w.Send("GET", form+"/unfinished", nil, about("3", "go")).Is(http.StatusOK)
}

func TestAnonymousSession(t *testing.T) {
	w := api.New(t)
	form, key := w.AppForm(api.Object{"once": true, "anonymous": true}, api.Object{"key": "stars"})
	session, header := w.Session(key, form, api.Object{"user": user("1")})
	var sent models.SentResponse
	w.Send("POST", form+"/responses", api.Object{"answers": api.Object{}}, header).Into(http.StatusCreated, &sent)
	var used models.FormSession
	w.CallKey(key, "GET", form+"/sessions/"+session.ID.String(), nil).Into(http.StatusOK, &used)
	if used.UsedAt == nil || used.ResponseID != nil || !used.UsedAt.Equal(used.UsedAt.Truncate(24*time.Hour)) || sent.Respondent != nil {
		t.Errorf("session = %+v, want no way to the response", used)
	}
	_, header = w.Session(key, form, api.Object{"user": user("1")})
	w.Send("POST", form+"/responses", api.Object{"answers": api.Object{}}, header).Problem(http.StatusConflict, "already-answered")
}

func TestWhereASessionWorks(t *testing.T) {
	w := api.New(t)
	form, _ := w.AppForm(nil, api.Object{"key": "name"})
	var shown models.Form
	w.Call("GET", form, nil).Into(http.StatusOK, &shown)
	key := w.Key("/namespaces/" + shown.NamespaceID.String())
	_, header := w.Session(key.Key, form, api.Object{})
	from := func(site string) api.Answer {
		at := header.Clone()
		at.Set("Origin", site)
		return w.Send("GET", form+"/answerable", nil, at)
	}
	from("https://anywhere.test").Is(http.StatusOK)

	update := func(sites ...string) api.Answer {
		return w.Call("PATCH", "/keys/"+key.ID.String(), api.Object{"sites": sites})
	}
	for _, wrong := range []string{"example.com", "http://example.com", "https://example.com/page", "https://a@example.com", "*"} {
		update(wrong).Problem(http.StatusBadRequest, "validation")
	}
	update("https://Example.com:443/", "http://localhost:3000").Is(http.StatusOK)
	from("https://example.com").Is(http.StatusOK)
	from("http://localhost:3000").Is(http.StatusOK)
	from("https://app.informd.test").Is(http.StatusOK) // Informd's own page
	from("https://anywhere.test").Problem(http.StatusForbidden, "site-not-approved")
	from("https://example.com.anywhere.test").Problem(http.StatusForbidden, "site-not-approved")
	w.Send("GET", form+"/answerable", nil, header).Is(http.StatusOK) // the app's server
	entry := api.Entry(t, w.AuditLog(w.Owner, "/namespaces/"+shown.NamespaceID.String()+"/audit-log"), models.AuditKeyChanged)
	if entry.After == nil || !strings.Contains(string(*entry.After), "https://example.com") {
		t.Errorf("entry = %+v", entry)
	}
}

// The other way to use a form: Informd's page, and back.
func TestGoingToInformdAndBack(t *testing.T) {
	w := api.New(t)
	form, _ := w.AppForm(nil, api.Object{"key": "name"})
	var shown models.Form
	w.Call("GET", form, nil).Into(http.StatusOK, &shown)
	key := w.Key("/namespaces/" + shown.NamespaceID.String())
	back := func(address string) api.Answer {
		return w.CallKey(key.Key, "POST", form+"/sessions", api.Object{"return_url": address})
	}
	back("https://example.com/done").Problem(http.StatusBadRequest, "validation") // no site was approved
	w.Call("PATCH", "/keys/"+key.ID.String(), api.Object{"sites": []string{"https://example.com"}}).Is(http.StatusOK)
	for _, wrong := range []string{"https://evil.test/", "https://example.com.evil.test/", "https://example.com@evil.test/", "http://example.com/", "javascript:alert(1)", "//example.com"} {
		back(wrong).Problem(http.StatusBadRequest, "validation")
	}
	var session models.FormSession
	back("https://example.com/events/34?tab=forms#top").Into(http.StatusCreated, &session)
	want := "https://example.com/events/34?form_session=" + session.ID.String() + "&tab=forms#top"
	if session.ReturnURL == nil || *session.ReturnURL != want {
		t.Errorf("back to %v, want %s", session.ReturnURL, want)
	}
	if session.URL != "https://app.informd.test"+strings.Replace(form, "/forms/", "/f/", 1)+"?session="+session.Token {
		t.Errorf("url = %s", session.URL)
	}
	var page models.AnswerableForm
	w.Send("GET", form+"/answerable", nil, http.Header{"X-Form-Session": {session.Token}}).Into(http.StatusOK, &page)
	if page.Prepared == nil || page.Prepared.ReturnURL == nil || *page.Prepared.ReturnURL != want {
		t.Errorf("the page isn't told where to go back: %+v", page.Prepared)
	}
}

func TestSessionsThatAreRefused(t *testing.T) {
	w := api.New(t)
	form, key := w.AppForm(nil, api.Object{"key": "age", "type": "integer"})
	other, otherKey := w.AppForm(nil, api.Object{"key": "age"})
	var draft models.Draft
	w.Call("GET", form+"/draft", nil).Into(http.StatusOK, &draft)
	age := draft.Pages[0].Questions[0].ID.String()

	wrong := w.CallKey(key, "POST", form+"/sessions", api.Object{
		"answers": api.Object{age: "old"}, "locked": []string{form[len("/forms/"):]}, "hidden": api.Object{"source": "x"}, "expires_at": time.Now().AddDate(1, 0, 0),
	})
	wrong.Problem(http.StatusBadRequest, "validation")
	for _, field := range []string{"answers." + age, "locked", "hidden.source", "expires_at"} {
		if !strings.Contains(string(wrong.Body), `"field":"`+field+`"`) {
			t.Errorf("no problem at %s: %s", field, wrong.Body)
		}
	}
	w.CallKey(otherKey, "POST", form+"/sessions", api.Object{}).Is(http.StatusNotFound)
	w.Call("POST", form+"/sessions", api.Object{}).Is(http.StatusUnauthorized) // only an app's server

	session, header := w.Session(key, form, api.Object{})
	w.Send("GET", other+"/answerable", nil, header).Problem(http.StatusForbidden, "session-doesnt-work")
	w.Send("GET", form+"/answerable", nil, http.Header{"X-Form-Session": {session.ID.String()}}).Problem(http.StatusForbidden, "session-doesnt-work")
	_, err := w.DB.Pool.Exec(t.Context(), `UPDATE form_sessions SET expires_at = now() - interval '2 days'`)
	if err != nil {
		t.Fatal(err)
	}
	w.Send("GET", form+"/answerable", nil, header).Problem(http.StatusForbidden, "session-doesnt-work")
	w.RunJob("form_sessions.cleanup", nil)
	w.CallKey(key, "GET", form+"/sessions/"+session.ID.String(), nil).Is(http.StatusNotFound)

	w.Call("PUT", form+"/settings", api.Object{"audience": "signed_in"}).Is(http.StatusOK)
	w.CallKey(key, "POST", form+"/sessions", api.Object{}).Problem(http.StatusConflict, "not-for-apps")
	w.Call("PUT", w.Form(api.Object{"key": "a"})+"/settings", api.Object{"audience": "app"}).Problem(http.StatusBadRequest, "validation")
}
