package app_keys_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"Informd/internal/testsetup/api"

	informd "github.com/TrieOH/TheTree/sdk/go/Informd"
)

// The whole of what an app does, through the Go SDK: it tells when the two no
// longer fit.
func TestSDK(t *testing.T) { //nolint:gocyclo,funlen // one long story, with a check at each step
	w := api.New(t)
	created := w.Key(setup(w).org)
	srv := httptest.NewServer(w.App.Handler)
	t.Cleanup(srv.Close)
	client, ctx := informd.New(informd.Config{BaseURL: srv.URL, Key: created.Key}), informd.ActingFor(t.Context(), "admin-1")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	namespace, err := client.CreateNamespace(ctx, informd.CreateNamespaceRequest{Name: "UFRJ", OrganizationID: *created.OrganizationID, ExternalID: new("ufrj")})
	must(err)
	found, err := client.ListNamespaces(ctx, "ufrj")
	must(err)
	if len(found) != 1 || found[0].ID != namespace.ID {
		t.Errorf("namespaces = %+v", found)
	}
	group, err := client.CreateGroup(ctx, namespace.ID, informd.CreateGroupRequest{Name: "SIAC"})
	must(err)
	group, err = client.UpdateGroup(ctx, group.ID, informd.UpdateRequest{ExternalID: new("event-1")})
	must(err)
	if *group.ExternalID != "event-1" || group.Name != "SIAC" {
		t.Errorf("group = %+v", group)
	}

	form, err := client.CreateForm(ctx, informd.CreateFormRequest{Title: "Feedback", GroupID: &group.ID})
	must(err)
	form, err = client.SetFormTags(ctx, form.ID, informd.TagRef{ExternalID: new("2026"), Name: "2026"})
	must(err)
	form.Settings.Audience, form.Settings.Once = informd.AudienceApp, true
	_, err = client.SetFormSettings(ctx, form.ID, form.Settings)
	must(err)
	draft, err := client.GetDraft(ctx, form.ID)
	must(err)
	draft.Pages = []informd.FormPage{{Title: "Page", Questions: []informd.Question{
		{Key: "name", Title: "Name", Type: informd.QuestionText, Required: true},
		{Key: "stars", Title: "How was it?", Type: informd.QuestionRating, Scale: &informd.Scale{Min: 1, Max: 5}},
	}}}
	draft, err = client.SaveDraft(ctx, form.ID, *draft)
	must(err)
	_, err = client.PublishForm(ctx, form.ID)
	must(err)
	name, stars := draft.Pages[0].Questions[0].ID, draft.Pages[0].Questions[1].ID

	_, err = client.CreateFormSession(ctx, form.ID, informd.CreateFormSessionRequest{})
	if !informd.Is(err, "validation") {
		t.Errorf("a session for nobody = %v", err)
	}
	activity := informd.TagRef{ExternalID: new("act-7"), Name: "Go"}
	session, err := client.CreateFormSession(ctx, form.ID, informd.CreateFormSessionRequest{
		User: &informd.AppUser{ID: "42", Name: new("Ana")}, Answers: informd.Answers{name: informd.Answer("Ana")}, Locked: []uuid.UUID{name},
		Tags: []informd.TagRef{activity},
	})
	must(err)
	// This is the person's browser.
	w.Send("POST", "/forms/"+form.ID.String()+"/responses", api.Object{"answers": api.Object{stars.String(): 4}}, http.Header{"X-Form-Session": {session.Token}}).Is(http.StatusCreated)

	session, err = client.GetFormSession(ctx, form.ID, session.ID)
	must(err)
	response, err := client.GetResponse(ctx, form.ID, *session.ResponseID)
	must(err)
	var given int
	answered, err := response.Answer("stars", &given)
	must(err)
	if !answered || given != 4 || response.Respondent.ID != "42" || response.Respondent.Kind != informd.RespondentAppUser || *response.Tags[0].ExternalID != "act-7" {
		t.Errorf("response = %+v, %d stars", response, given)
	}
	_, err = client.CorrectResponse(ctx, form.ID, response.ID, informd.Answers{name: informd.Answer("Ana"), stars: informd.Answer(5)})
	must(err)
	corrections, err := client.ListCorrections(ctx, form.ID, response.ID)
	must(err)
	if len(corrections) != 1 || corrections[0].CorrectedBy != created.ID {
		t.Errorf("corrections = %+v", corrections)
	}
	of := informd.ResponseFilter{ExternalTagID: "act-7", RespondentID: "42", QuestionID: &stars, Answer: "5"}
	count := 0
	for r, err := range client.Responses(ctx, form.ID, of) {
		must(err)
		if r.ID == response.ID {
			count++
		}
	}
	results, err := client.GetResults(ctx, form.ID, of)
	must(err)
	if count != 1 || results.Responses != 1 || results.Questions[1].Numbers.Average != 5 {
		t.Errorf("%d responses, results = %+v", count, results)
	}
	var file bytes.Buffer
	must(client.ExportResponses(ctx, form.ID, of, &file))
	if !strings.Contains(file.String(), "How was it?") {
		t.Errorf("file = %s", file.String())
	}

	must(client.DeleteResponse(ctx, form.ID, response.ID))
	_, err = client.GetResponse(ctx, form.ID, response.ID)
	if !informd.IsNotFound(err) {
		t.Errorf("a deleted response = %v", err)
	}
	erased, err := client.EraseUser(ctx, informd.Where{GroupID: &group.ID}, "42")
	must(err)
	if erased.Responses != 0 {
		t.Errorf("erased = %+v, and it was deleted already", erased)
	}
	copies, err := client.DuplicateGroupForms(ctx, group.ID, form.Tags[0].ID, informd.TagRef{ExternalID: new("2027"), Name: "2027"})
	must(err)
	_, err = client.CloseForm(ctx, form.ID)
	must(err)
	forms, err := client.ListForms(ctx, informd.FormFilter{GroupID: &group.ID, ExternalTagID: "2027"})
	must(err)
	if len(copies) != 1 || len(forms) != 1 || forms[0].ID != copies[0].ID {
		t.Errorf("forms of 2027 = %+v", forms)
	}
}
