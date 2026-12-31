// Package api is for tests only: Informd as it runs in production, over a
// test's database. Its tests are in the external test package of the feature
// they are about, because it imports every feature.
package api

import (
	"maps"
	"net/http"
	"strings"
	"testing"
	"uuid"

	"Informd/internal/app"
	"Informd/internal/storage"
	"Informd/internal/testsetup"
	"Informd/models"

	"lib/testing/apitest"
	"lib/testing/mailtest"
	"lib/testing/pgtest"

	"github.com/TrieOH/TheTree/sdk/go/IdentityX/idxtest"
	"github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/backend/jobs"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/jobs/jobstest"
)

// API is a running Informd. Only what's outside of it is the test's.
type API struct {
	*idxtest.IdentityX

	T    *testing.T
	App  *apitest.App
	DB   *pgtest.Database
	Jobs *jobstest.Queue
	// Storage is where files go.
	Storage *Storage

	Owner *idxtest.Person
	// Unverified has an address nobody checked.
	Unverified *idxtest.Person
	// Staff works at Informd.
	Staff *idxtest.Person

	inbox *mailtest.Inbox
}

type (
	Object = apitest.Object
	Answer = apitest.Answer
)

func New(t *testing.T, settings ...func(*app.Config)) *API {
	t.Helper()
	people := idxtest.New(t)
	w := &API{
		IdentityX: people, T: t, DB: testsetup.Postgres(t), Jobs: jobstest.New(), Storage: newStorage(t), inbox: mailtest.Start(t).Inbox(t),
	}
	w.Owner, w.Unverified, w.Staff = w.Person(), w.Person(), w.Person()
	w.Unverified.Unverify()

	login := people.Config()
	cfg := app.Config{
		IdentityX:     identityx.Config{URL: login.BaseURL, APIKey: login.APIKey, ProjectID: login.ProjectID},
		Postgres:      w.DB.Config(),
		SMTP:          w.inbox.Config(),
		Storage:       storage.Config{Endpoint: w.Storage.URL, Bucket: "files", AccessKeyID: "id", SecretAccessKey: "secret"},
		EncryptionKey: strings.Repeat("ab", 32),
		StaffIDs:      []uuid.UUID{w.Staff.ID},
		StaffEmail:    "staff@informd.test",
		AppURL:        "https://app.informd.test",
	}
	cfg.AppName, cfg.APIURL, cfg.ClientIPHeader, cfg.DisableRateLimit, cfg.DebugMode = "informd", "http://informd.test", "none", true, true
	for _, set := range settings {
		set(&cfg)
	}
	w.App = apitest.Open(t, app.New(cfg, jobs.OnQueue(w.Jobs)))
	return w
}

// Call sends a request as the owner of what the test makes.
func (w *API) Call(method, path string, body any) Answer {
	w.T.Helper()
	return w.CallAs(w.Owner, method, path, body)
}

func (w *API) CallAs(who *idxtest.Person, method, path string, body any) Answer {
	w.T.Helper()
	return w.App.As(who.Token()).Call(method, path, body)
}

// Anyone sends a request without signing in.
func (w *API) Anyone(method, path string, body any) Answer {
	w.T.Helper()
	return w.App.Call(method, path, body)
}

// CallKey sends a request as an app, with its key.
func (w *API) CallKey(key, method, path string, body any) Answer {
	w.T.Helper()
	return w.App.WithKey(key).Call(method, path, body)
}

// Send sends a request with headers of its own.
func (w *API) Send(method, path string, body any, header http.Header) Answer {
	w.T.Helper()
	client := w.App.Client
	for name := range header {
		client = client.With(name, header.Get(name))
	}
	return client.Call(method, path, body)
}

// Sent runs the jobs that wait, and is the emails sent so far.
func (w *API) Sent() []mailtest.Email {
	w.T.Helper()
	w.Jobs.Work(w.T)
	return w.inbox.All(w.T)
}

// Key makes an app key for a place, given by its path.
func (w *API) Key(place string) (key models.CreatedAppKey) {
	w.T.Helper()
	w.Call("POST", place+"/keys", Object{"name": "app"}).Into(http.StatusCreated, &key)
	return key
}

// RunJob runs a job, and those it queues. arg is nil for one that takes nothing.
func (w *API) RunJob(name string, arg any) {
	w.T.Helper()
	err := w.Jobs.Enqueue(w.T.Context(), libjobs.New(name, arg))
	if err != nil {
		w.T.Fatal(err)
	}
	w.Jobs.Work(w.T)
}

// AuditLog reads an audit log as someone.
func (w *API) AuditLog(who *idxtest.Person, path string) (list models.AuditEntryList) {
	w.T.Helper()
	w.CallAs(who, "GET", path, nil).Into(http.StatusOK, &list)
	return list
}

// Entry is the newest entry of an action.
func Entry(t *testing.T, list models.AuditEntryList, action models.AuditAction) models.AuditEntry {
	t.Helper()
	for _, e := range list.Items {
		if e.Action == action {
			return e
		}
	}
	t.Fatalf("no %s in %+v", action, list.Items)
	return models.AuditEntry{}
}

// Join puts someone somewhere, without an invitation. place is a path, like
// "/forms/" and its ID.
func (w *API) Join(place string, who *idxtest.Person, role models.Role) {
	w.T.Helper()
	kind, id, _ := strings.Cut(strings.TrimPrefix(place, "/"), "s/")
	_, err := w.DB.Pool.Exec(w.T.Context(), `INSERT INTO members (`+kind+`_id, user_id, role) VALUES ($1, $2, $3)`, id, who.ID, role)
	if err != nil {
		w.T.Fatal(err)
	}
}

// Joined is a new person who is somewhere.
func (w *API) Joined(place string, role models.Role) *idxtest.Person {
	w.T.Helper()
	who := w.Person()
	w.Join(place, who, role)
	return who
}

// Form makes and publishes a form with one page of questions, and is its path.
// Each question needs a key, and gets the rest if it has none.
func (w *API) Form(questions ...Object) string {
	w.T.Helper()
	form := "/forms/" + w.Call("POST", "/forms", Object{"title": "Feedback"}).ID()
	w.Publish(form, Object{"title": "Page", "questions": Questions(questions...)})
	return form
}

// AppForm is Form in a namespace, for only the people of an app, and the app's
// key. more are settings to add.
func (w *API) AppForm(more Object, questions ...Object) (form, key string) {
	w.T.Helper()
	namespace := w.Call("POST", "/namespaces", Object{"name": "Univents"}).ID()
	form = "/forms/" + w.Call("POST", "/forms", Object{"title": "Feedback", "namespace_id": namespace}).ID()
	w.Publish(form, Object{"title": "Page", "questions": Questions(questions...)})
	settings := Object{"audience": "app"}
	maps.Copy(settings, more)
	w.Call("PUT", form+"/settings", settings).Is(http.StatusOK)
	return form, w.Key("/namespaces/" + namespace).Key
}

// Session starts one for a form, and is what to send with it.
func (w *API) Session(key, form string, body Object) (session models.FormSession, header http.Header) {
	w.T.Helper()
	w.CallKey(key, "POST", form+"/sessions", body).Into(http.StatusCreated, &session)
	return session, http.Header{"X-Form-Session": {session.Token}}
}

// Questions fills in what the questions leave out.
func Questions(questions ...Object) []Object {
	for _, q := range questions {
		for field, value := range (Object{"title": q["key"], "type": "text"}) {
			if q[field] == nil {
				q[field] = value
			}
		}
	}
	return questions
}

// Publish saves pages as a form's draft, and publishes it.
func (w *API) Publish(form string, pages ...Object) models.Draft {
	w.T.Helper()
	draft := w.Save(form, pages...)
	w.Call("POST", form+"/publish", nil).Is(http.StatusOK)
	return draft
}

// Save saves pages as a form's draft, on top of whatever it has.
func (w *API) Save(form string, pages ...Object) (draft models.Draft) {
	w.T.Helper()
	w.Call("GET", form+"/draft", nil).Into(http.StatusOK, &draft)
	w.Call("PUT", form+"/draft", Object{"revision": draft.Revision, "pages": pages}).Into(http.StatusOK, &draft)
	return draft
}

// Answerable is the form as whoever answers it sees it.
func (w *API) Answerable(form string) (shown models.AnswerableForm) {
	w.T.Helper()
	w.Anyone("GET", form+"/answerable", nil).Into(http.StatusOK, &shown)
	return shown
}
