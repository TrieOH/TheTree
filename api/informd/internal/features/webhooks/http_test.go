package webhooks_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"uuid"

	"Informd/internal/app"
	"Informd/internal/testsetup/api"
	"Informd/models"
)

// listener is an app that gets webhooks.
type listener struct {
	*httptest.Server

	secret string
	status int
	events []models.WebhookEvent
}

func listen(t *testing.T) *listener {
	t.Helper()
	l := &listener{status: http.StatusOK}
	l.Server = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mac := hmac.New(sha256.New, []byte(l.secret))
		mac.Write(body)
		if r.Header.Get("X-Informd-Signature") != hex.EncodeToString(mac.Sum(nil)) {
			t.Error("the signature is wrong")
		}
		var event models.WebhookEvent
		err := json.Unmarshal(body, &event)
		if err != nil {
			t.Error(err)
		}
		l.events = append(l.events, event)
		rw.WriteHeader(l.status)
		_, _ = rw.Write([]byte("got it\x00"))
	}))
	t.Cleanup(l.Close)
	return l
}

// got are the events since the last time, once every job is through.
func (l *listener) got(w *api.API) (types []string, events []models.WebhookEvent) {
	w.Jobs.Work(w.T)
	events, l.events = l.events, nil
	for _, e := range events {
		types = append(types, e.Type)
	}
	return types, events
}

func local(cfg *app.Config) { cfg.WebhookTrustedHosts = "127.0.0.1" }

// setup is an app's form, its key, and a webhook of its namespace.
func setup(t *testing.T, settings api.Object, webhook api.Object) (w *api.API, l *listener, form, key string, made models.Webhook) {
	t.Helper()
	w, l = api.New(t, local), listen(t)
	form, key = w.AppForm(settings, api.Object{"key": "name"})
	var shown models.Form
	w.Call("GET", form, nil).Into(http.StatusOK, &shown)
	webhook["name"], webhook["url"] = "Univents", l.URL
	w.Call("POST", "/namespaces/"+shown.NamespaceID.String()+"/webhooks", webhook).Into(http.StatusCreated, &made)
	l.secret = made.Secret
	return w, l, form, key, made
}

func same(a []string, b ...string) bool { return slices.Equal(a, b) }

func TestTellingAnApp(t *testing.T) {
	w, l, form, key, _ := setup(t, api.Object{"editable": true}, api.Object{})
	session, header := w.Session(key, form, api.Object{"user": api.Object{"id": "42"}})
	id := w.Send("POST", form+"/responses", api.Object{"answers": api.Object{}}, header).ID()
	types, events := l.got(w)
	if !same(types, models.EventResponseSent) || events[0].ResponseID.String() != id || *events[0].SessionID != session.ID || events[0].NamespaceID == nil || events[0].GroupID != nil {
		t.Fatalf("events = %+v", events)
	}

	question := w.Call("GET", form+"/responses/"+id, nil)
	var full models.ResponseInFull
	question.Into(http.StatusOK, &full)
	name := full.Asked.Pages[0].Questions[0].ID.String()
	w.Send("PUT", form+"/my-response", api.Object{"answers": api.Object{name: "Ana"}}, header).Is(http.StatusOK)
	w.CallKey(key, "PUT", form+"/responses/"+id+"/answers", api.Object{"answers": api.Object{name: "Bia"}}).Is(http.StatusOK)
	w.Call("DELETE", form+"/responses/"+id, nil).Is(http.StatusNoContent)
	w.Call("POST", form+"/close", nil).Is(http.StatusOK)
	w.Call("POST", form+"/open", nil).Is(http.StatusOK)
	w.Publish(form, api.Object{"title": "Page", "questions": api.Questions(api.Object{"key": "other"})})
	types, _ = l.got(w)
	if !same(types, models.EventResponseEdited, models.EventResponseCorrected, models.EventResponseDeleted, models.EventFormClosed, models.EventFormOpened, models.EventFormPublished) {
		t.Errorf("events = %v", types)
	}
}

// The moment an event comes could say who it was, so it doesn't say which
// response.
func TestAnonymousFormsStaySo(t *testing.T) {
	w, l, form, key, _ := setup(t, api.Object{"anonymous": true}, api.Object{})
	_, header := w.Session(key, form, api.Object{"user": api.Object{"id": "42"}})
	w.Send("POST", form+"/responses", api.Object{"answers": api.Object{}}, header).Is(http.StatusCreated)
	_, events := l.got(w)
	if len(events) != 1 || events[0].ResponseID != nil || events[0].SessionID != nil {
		t.Errorf("events = %+v", events)
	}
}

func TestOnlyWhatItWants(t *testing.T) {
	w, l, form, _, made := setup(t, nil, api.Object{"event_types": []string{"form.*"}})
	webhook := "/webhooks/" + made.ID.String()
	w.Call("PUT", form+"/settings", api.Object{"audience": "anyone"}).Is(http.StatusOK)
	send := func() {
		w.Anyone("POST", form+"/responses", api.Object{"answers": api.Object{}}).Is(http.StatusCreated)
	}
	send()
	w.Call("POST", form+"/close", nil).Is(http.StatusOK)
	if types, _ := l.got(w); !same(types, models.EventFormClosed) {
		t.Errorf("events = %v", types)
	}
	w.Call("PATCH", webhook, api.Object{"event_types": []string{"response.sent", "x"}}).Problem(http.StatusBadRequest, "validation")
	w.Call("PATCH", webhook, api.Object{"event_types": []string{"response.sent"}, "paused": true}).Is(http.StatusOK)
	w.Call("POST", form+"/open", nil).Is(http.StatusOK)

	// While it's paused events wait, and a test goes through.
	send()
	w.Call("POST", webhook+"/test", nil).Is(http.StatusCreated)
	if types, _ := l.got(w); !same(types, models.EventTest) {
		t.Errorf("while paused = %v", types)
	}
	w.Call("PATCH", webhook, api.Object{"paused": false}).Is(http.StatusOK)
	if types, _ := l.got(w); !same(types, models.EventResponseSent) {
		t.Errorf("after the pause = %v", types)
	}

	var changed models.Webhook
	w.Call("POST", webhook+"/rotate-secret", nil).Into(http.StatusOK, &changed)
	if changed.Secret == made.Secret {
		t.Error("the secret is the same")
	}
	l.secret = changed.Secret
	send()
	w.Call("DELETE", webhook, nil).Is(http.StatusNoContent)
	if types, _ := l.got(w); len(types) != 0 {
		t.Errorf("a deleted webhook got %v", types)
	}
}

func TestDeliveries(t *testing.T) {
	w, l, form, key, made := setup(t, nil, api.Object{})
	webhook := "/webhooks/" + made.ID.String()
	deliveries := func(query string) []models.WebhookDelivery {
		var page models.WebhookDeliveryPage
		w.Call("GET", webhook+"/deliveries"+query, nil).Into(http.StatusOK, &page)
		return page.Items
	}
	_, header := w.Session(key, form, api.Object{})
	w.Send("POST", form+"/responses", api.Object{"answers": api.Object{}}, header).Is(http.StatusCreated)
	_, first := l.got(w)
	sent := deliveries("?status=delivered")
	if len(sent) != 1 || sent[0].Attempts != 1 || *sent[0].ResponseStatus != http.StatusOK || *sent[0].ResponseBody != "got it" {
		t.Fatalf("deliveries = %+v", sent)
	}
	w.Call("POST", webhook+"/deliveries/"+sent[0].ID.String()+"/resend", nil).Is(http.StatusOK)
	_, again := l.got(w)
	if len(again) != 1 || again[0].EventID != first[0].EventID {
		t.Error("the same event has another ID")
	}

	// An app that is down gets it later, and in the end it counts as failed.
	l.status = http.StatusInternalServerError
	w.Call("POST", webhook+"/deliveries/"+sent[0].ID.String()+"/resend", nil).Is(http.StatusOK)
	l.got(w)
	if waiting := deliveries("?status=pending"); len(waiting) != 1 || waiting[0].Attempts != 1 || *waiting[0].ResponseStatus != http.StatusInternalServerError {
		t.Errorf("after an error = %+v", waiting)
	}

	_, err := w.Pool.Exec(t.Context(), `UPDATE webhook_deliveries SET created_at = now() - interval '31 days'`)
	if err != nil {
		t.Fatal(err)
	}
	w.RunJob("webhooks.cleanup", nil)
	if left := deliveries(""); len(left) != 0 {
		t.Errorf("%d deliveries left", len(left))
	}
}

func TestWhoHasWebhooks(t *testing.T) {
	w, _, form, key, made := setup(t, nil, api.Object{})
	place := "/namespaces/" + made.NamespaceID.String()
	body := api.Object{"name": "x", "url": "https://example.com"}
	w.CallAs(w.Joined(place, models.RoleMember), "GET", place+"/webhooks", nil).Is(http.StatusForbidden)
	w.CallAs(uuid.NewV7(), "DELETE", "/webhooks/"+made.ID.String(), nil).Is(http.StatusNotFound)
	w.CallKey(key, "GET", place+"/webhooks", nil).Is(http.StatusUnauthorized)
	for _, url := range []string{"http://example.com", "https://10.0.0.1", "https://localhost"} {
		w.Call("POST", place+"/webhooks", api.Object{"name": "x", "url": url}).Problem(http.StatusBadRequest, "webhook-url-not-allowed")
	}
	for range 9 {
		w.Call("POST", place+"/webhooks", body).Is(http.StatusCreated)
	}
	w.Call("POST", place+"/webhooks", body).Problem(http.StatusConflict, "too-many-webhooks")
	w.Call("GET", form, nil).Is(http.StatusOK)
}
