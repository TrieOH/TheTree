package responses_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"Informd/internal/testsetup/api"
	"Informd/models"

	"github.com/TrieOH/TheTree/sdk/go/IdentityX/idxtest"
)

func settings(audience string, once, anonymous bool) api.Object {
	return api.Object{"audience": audience, "once": once, "anonymous": anonymous}
}

func TestWhoAnswers(t *testing.T) {
	w := api.New(t)
	form := w.Form(api.Object{"key": "name"})
	ana, bia := w.Person(), w.Person()
	answer := func(who *idxtest.Person) api.Answer {
		return w.CallAs(who, "POST", form+"/responses", api.Object{"answers": api.Object{}})
	}
	nobody := func() api.Answer { return w.Anyone("POST", form+"/responses", api.Object{"answers": api.Object{}}) }

	// Anyone may, and whoever is signed in is known.
	nobody().Is(http.StatusCreated)
	w.Send("POST", form+"/responses", api.Object{"answers": api.Object{}}, http.Header{"Authorization": {"Bearer old"}}).Is(http.StatusCreated)
	var known models.Response
	answer(ana).Into(http.StatusCreated, &known)
	if known.Respondent == nil || known.Respondent.ID != ana.ID.String() || *known.Respondent.Email != ana.Email {
		t.Errorf("respondent = %+v, want ana", known.Respondent)
	}

	w.Call("PUT", form+"/settings", settings("anyone", true, false)).Problem(http.StatusBadRequest, "validation")
	w.Call("PUT", form+"/settings", settings("signed_in", true, false)).Is(http.StatusOK)
	nobody().Problem(http.StatusUnauthorized, "sign-in-to-answer")
	w.Anyone("GET", form+"/answerable", nil).Problem(http.StatusUnauthorized, "sign-in-to-answer")

	// Ana's earlier response counts for what is shown to her.
	shown := func(who *idxtest.Person) (got models.AnswerableForm) {
		w.CallAs(who, "GET", form+"/answerable", nil).Into(http.StatusOK, &got)
		return got
	}
	if !shown(ana).AlreadyAnswered || shown(bia).AlreadyAnswered {
		t.Error("the form doesn't know who answered")
	}
	answer(bia).Is(http.StatusCreated)
	answer(bia).Problem(http.StatusConflict, "already-answered")
}

func TestAnonymous(t *testing.T) {
	w := api.New(t)
	form := w.Form(api.Object{"key": "opinion"}, api.Object{"key": "contact", "type": "email"})
	question := w.Answerable(form).Pages[0].Questions[0].ID.String()
	w.Call("PUT", form+"/settings", settings("signed_in", true, true)).Problem(http.StatusConflict, "form-reveals")
	w.Publish(form, api.Object{"title": "Page", "questions": api.Questions(api.Object{"id": question, "key": "opinion"})})
	w.Call("PUT", form+"/settings", settings("signed_in", true, true)).Is(http.StatusOK)
	w.Save(form, api.Object{"title": "Page", "questions": api.Questions(api.Object{"id": question, "key": "opinion"}, api.Object{"key": "cpf", "type": "cpf"})})
	w.Call("POST", form+"/publish", nil).Problem(http.StatusBadRequest, "validation")

	ana := w.Person()
	body := api.Object{"answers": api.Object{question: "Bad"}, "idempotency_key": ana.ID.String()}
	first := w.CallAs(ana, "POST", form+"/responses", body).ID()
	if again := w.CallAs(ana, "POST", form+"/responses", body).ID(); again != first {
		t.Error("a retry of an anonymous response isn't the same one")
	}
	body["idempotency_key"] = nil
	w.CallAs(ana, "POST", form+"/responses", body).Problem(http.StatusConflict, "already-answered")
	body["email"] = ana.Email
	w.CallAs(w.Person(), "POST", form+"/responses", body).Problem(http.StatusBadRequest, "validation")

	// Nothing that is shown or saved says it was Ana, or when.
	var list models.ResponsePage
	w.Call("GET", form+"/responses", nil).Into(http.StatusOK, &list)
	got := list.Items[0]
	if len(list.Items) != 1 || got.Respondent != nil || got.Email != nil || got.StartedAt != got.StartedAt.Truncate(24*time.Hour) || got.ID[6]>>4 != 4 {
		t.Errorf("response = %+v", got)
	}
	var row string
	err := w.DB.Pool.QueryRow(t.Context(), `SELECT r::text FROM responses r`).Scan(&row)
	if err != nil || strings.Contains(row, ana.ID.String()) {
		t.Errorf("the database says who it was: %s (%v)", row, err)
	}

	w.Call("PUT", form+"/settings", settings("signed_in", true, false)).Problem(http.StatusConflict, "anonymity-is-settled")
	w.Call("PUT", form+"/settings", settings("signed_in", false, true)).Is(http.StatusOK)
}
