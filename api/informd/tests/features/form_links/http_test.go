package form_links_test

import (
	"net/http"
	"testing"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

func TestPrivateLinks(t *testing.T) {
	w := api.New(t)
	form, other := w.Form(api.Object{"key": "name"}), w.Form(api.Object{"key": "name"})
	member := w.Joined(form, "member")
	w.Call("PUT", form+"/settings", api.Object{"audience": "invited", "once": true}).Is(http.StatusOK)
	links := func(body api.Object) []models.FormLink {
		t.Helper()
		var got struct{ Items []models.FormLink }
		w.Call("POST", form+"/links", body).Into(http.StatusCreated, &got)
		return got.Items
	}
	answer := func(form, token string) api.Answer {
		header := http.Header{}
		if token != "" {
			header.Set("X-Form-Link", token)
		}
		return w.Send("POST", form+"/responses", api.Object{"answers": api.Object{}}, header)
	}

	w.CallAs(member, "POST", form+"/links", api.Object{}).Is(http.StatusForbidden)
	named := links(api.Object{"emails": []string{"ana@x.com", "bia@x.com", "Ana@x.com"}, "send_emails": true})
	if len(named) != 2 {
		t.Fatalf("links = %+v, want one for each address", named)
	}
	mail := w.Sent()
	if len(mail) != 2 || (!mail[0].Contains(named[0].Token) && !mail[1].Contains(named[0].Token)) {
		t.Errorf("mail = %+v", mail)
	}

	answer(form, "").Problem(http.StatusForbidden, "link-needed")
	w.Call("POST", form+"/responses", api.Object{"answers": api.Object{}}).Problem(http.StatusForbidden, "link-needed")
	answer(form, named[0].ID.String()+".made-up").Problem(http.StatusForbidden, "link-doesnt-work")
	answer(other, named[0].Token).Problem(http.StatusForbidden, "link-doesnt-work")
	var response models.Response
	answer(form, named[0].Token).Into(http.StatusCreated, &response)
	if response.Respondent.Kind != models.RespondentInvited || response.Respondent.Email == nil || *response.Respondent.Email != *named[0].Email {
		t.Errorf("respondent = %+v, want whose link it is", response.Respondent)
	}
	answer(form, named[0].Token).Problem(http.StatusConflict, "already-answered")

	// One for anybody can be used by many, and says nothing of them.
	open := links(api.Object{})[0]
	answer(form, open.Token).Is(http.StatusCreated)
	answer(form, open.Token).Into(http.StatusCreated, &response)
	if response.Respondent != nil {
		t.Errorf("respondent = %+v, want nobody", response.Respondent)
	}

	// The same person keeps their link, and a deleted one stops working.
	if again := links(api.Object{"emails": []string{"bia@x.com"}}); again[0].Token != named[1].Token {
		t.Error("someone with a link got another")
	}
	w.Call("DELETE", form+"/links/"+named[1].ID.String(), nil).Is(http.StatusNoContent)
	w.Call("DELETE", other+"/links/"+open.ID.String(), nil).Is(http.StatusNotFound)
	answer(form, named[1].Token).Problem(http.StatusForbidden, "link-doesnt-work")
	_, err := w.DB.Pool.Exec(t.Context(), `UPDATE form_links SET expires_at = now() - interval '1 minute'`)
	if err != nil {
		t.Fatal(err)
	}
	answer(form, open.Token).Problem(http.StatusForbidden, "link-doesnt-work")
}
