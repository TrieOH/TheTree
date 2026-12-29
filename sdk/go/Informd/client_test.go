package informd

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"
)

func serve(t *testing.T, status int, body string) (client *Client, sent func() *http.Request) {
	t.Helper()
	var last *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		last = r
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return New(Config{BaseURL: srv.URL + "/", Key: "informd_v1_app_x"}), func() *http.Request { return last }
}

func TestWhoIsCalling(t *testing.T) {
	client, sent := serve(t, http.StatusOK, `{"title": "Feedback"}`)
	form, err := client.GetForm(ActingFor(t.Context(), "user-42"), uuid.New())
	if err != nil || form.Title != "Feedback" {
		t.Fatalf("form = %+v, %v", form, err)
	}
	if h := sent().Header; h.Get("X-Api-Key") != "informd_v1_app_x" || h.Get("X-Acting-User") != "user-42" {
		t.Errorf("headers = %v", h)
	}
}

func TestErrorReadsTheProblem(t *testing.T) {
	client, _ := serve(t, http.StatusBadRequest, `{"type":"https://api.informd.test/problems/validation","status":400,
		"title":"Validation Failed","detail":"invalid","errors":[{"field":"title","message":"this field is required"}]}`)
	_, err := client.CreateForm(t.Context(), CreateFormRequest{})
	refused := &Error{}
	ok := errors.As(err, &refused)
	if !ok || !Is(err, "validation") || IsNotFound(err) || len(refused.Fields) != 1 || refused.Fields[0].Field != "title" {
		t.Errorf("err = %+v", err)
	}
}

// What answers isn't always Informd, like a proxy that is down.
func TestErrorThatIsNoProblem(t *testing.T) {
	client, _ := serve(t, http.StatusBadGateway, "<html>")
	err := client.DeleteResponse(context.Background(), uuid.New(), uuid.New())
	refused := &Error{}
	ok := errors.As(err, &refused)
	if !ok || refused.Status != http.StatusBadGateway || refused.Detail != "Bad Gateway" || Is(err, "not-found") {
		t.Errorf("err = %+v", err)
	}
}
