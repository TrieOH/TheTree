// Package api is for tests only: Informd as app.Build puts it together, over a
// test's database. Its tests are in the external test package of the feature
// they are about, because it imports every feature.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	spec "Informd"
	"Informd/gen/problems"
	"Informd/internal/app"
	"Informd/internal/storage"
	"Informd/internal/testsetup"
	"Informd/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/backend/backendtest"
	"github.com/TrieOH/ts/kit/httpserver"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/jackc/pgx/v5/pgxpool"
)

const url = "http://informd.test"

// API is the whole of Informd over a test database. Only what's outside of it
// is replaced.
type API struct {
	T       *testing.T
	Pool    *pgxpool.Pool
	Handler http.Handler
	Jobs    *backendtest.Jobs
	Owner   uuid.UUID
	// Unverified has an address nobody checked.
	Unverified uuid.UUID
	// Staff works at Informd.
	Staff uuid.UUID

	// Closed has when each person closed their account in IdentityX. Closing
	// answers instead of it when someone closes theirs.
	Closed  sync.Map
	Closing func(rw http.ResponseWriter, who uuid.UUID)

	mail *mailbox
	// Storage is where files go.
	Storage *Storage
}

type Object = map[string]any

func New(t *testing.T, settings ...func(*app.Config)) *API {
	t.Helper()
	w := &API{T: t, Pool: testsetup.New(t).Pool, Jobs: &backendtest.Jobs{}, Owner: uuid.NewV7(), Unverified: uuid.NewV7(), Staff: uuid.NewV7()}
	mailbox, sender := newMailbox(t)
	w.mail, w.Storage = mailbox, newStorage(t)
	cfg := app.Config{}
	cfg.AppName, cfg.APIURL, cfg.ClientIPHeader, cfg.DisableRateLimit, cfg.DebugMode = "informd", url, "none", true, true
	cfg.EncryptionKey = strings.Repeat("ab", 32)
	cfg.Storage = storage.Config{Endpoint: w.Storage.URL, Bucket: "files", AccessKeyID: "id", SecretAccessKey: "secret"}
	cfg.StaffIDs, cfg.StaffEmail = []uuid.UUID{w.Staff}, "staff@informd.test"
	cfg.AppURL = "https://app.informd.test"
	for _, set := range settings {
		set(&cfg)
	}
	handler, closeAll, err := backend.Open(t.Context(), backend.App{
		Name: cfg.AppName, Spec: spec.OpenAPISpec, Operations: problems.Operations, Server: cfg.Server, CORS: cfg.CORS,
		Errors: problems.Mapper(nil), Problems: problems.Docs,
		Modules: []backend.Module{{Name: "test", Open: func(_ context.Context, d *backend.Deps) (backend.Close, error) {
			d.DB, d.Jobs, d.Email = w.Pool, w.Jobs, sender
			d.IDX = &backend.IdentityX{Client: w.people(), Auth: httpserver.Authenticators{JWT: actor, APIKey: actor}.Primitives()}
			return backend.NoClose, nil
		}}},
		Build: app.Build(cfg),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = closeAll(context.Background()) })
	w.Handler = handler
	return w
}

// actor signs in whoever the token names: in these tests a token is just the
// actor's ID.
func actor(ctx context.Context, token string) (context.Context, error) {
	id, err := uuid.Parse(token)
	if err != nil {
		return ctx, &idx.InvalidTokenError{Cause: err}
	}
	return idx.WithIdentity(ctx, &idx.Identity{
		Sub: idx.Subject{ID: id, Type: idx.HumanActorType, Email: new(AddressOf(id)), VerifiedAt: new(time.Now())}, Cred: idx.Credential{Type: idx.TokenCredentialType},
	}), nil
}

// AddressOf is someone's email address.
func AddressOf(who uuid.UUID) string { return who.String() + "@people.test" }

// people is an IdentityX that knows everyone.
func (w *API) people() *idx.Client {
	w.T.Helper()
	mux := http.NewServeMux()
	reply := func(rw http.ResponseWriter, body any) {
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(body)
	}
	person := func(who uuid.UUID) Object {
		actor := Object{"id": who, "email": AddressOf(who)}
		if who != w.Unverified {
			actor["verified_at"] = time.Now()
		}
		if at, closed := w.Closed.Load(who); closed {
			actor["deactivated_at"] = at
		}
		return actor
	}
	mux.HandleFunc("GET /projects/{project}/actors/{actor}", func(rw http.ResponseWriter, r *http.Request) {
		// By ID, or by the address AddressOf makes.
		id, _, _ := strings.Cut(r.PathValue("actor"), "@")
		who, err := uuid.Parse(id)
		if err != nil {
			rw.WriteHeader(http.StatusNotFound)
			return
		}
		reply(rw, person(who))
	})
	mux.HandleFunc("POST /projects/{project}/actors:batch", func(rw http.ResponseWriter, r *http.Request) {
		var body struct {
			ActorIDs []uuid.UUID `json:"actor_ids"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		items := make([]Object, 0, len(body.ActorIDs))
		for _, who := range body.ActorIDs {
			items = append(items, person(who))
		}
		reply(rw, Object{"items": items})
	})
	mux.HandleFunc("POST /auth/deactivate", func(rw http.ResponseWriter, r *http.Request) {
		who, err := uuid.Parse(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if err != nil {
			rw.WriteHeader(http.StatusUnauthorized)
			return
		}
		if w.Closing != nil {
			w.Closing(rw, who)
			return
		}
		w.Closed.Store(who, time.Now())
		rw.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	w.T.Cleanup(srv.Close)
	client, err := idx.NewClient(idx.Config{BaseURL: srv.URL, APIKey: "key", ProjectID: uuid.NewV7()})
	if err != nil {
		w.T.Fatal(err)
	}
	w.T.Cleanup(func() { _ = client.Close() })
	return client
}

type Answer struct {
	T      *testing.T
	Status int
	Body   []byte
	Header http.Header
}

// Call sends a request as the owner of what the test makes.
func (w *API) Call(method, path string, body any) Answer {
	w.T.Helper()
	return w.CallAs(w.Owner, method, path, body)
}

func (w *API) CallAs(who uuid.UUID, method, path string, body any) Answer {
	w.T.Helper()
	return w.Send(method, path, body, http.Header{"Authorization": {"Bearer " + who.String()}})
}

// Anyone sends a request without signing in.
func (w *API) Anyone(method, path string, body any) Answer {
	w.T.Helper()
	return w.Send(method, path, body, http.Header{})
}

// CallKey sends a request as an app, with its key.
func (w *API) CallKey(key, method, path string, body any) Answer {
	w.T.Helper()
	return w.Send(method, path, body, http.Header{"X-Api-Key": {key}})
}

// Key makes an app key for a place, given by its path.
func (w *API) Key(place string) (key models.CreatedAppKey) {
	w.T.Helper()
	w.Call("POST", place+"/keys", Object{"name": "app"}).Into(http.StatusCreated, &key)
	return key
}

func (w *API) Send(method, path string, body any, header http.Header) Answer {
	w.T.Helper()
	var raw []byte
	if body != nil {
		var err error
		raw, err = json.Marshal(body)
		if err != nil {
			w.T.Fatal(err)
		}
	}
	req := httptest.NewRequestWithContext(w.T.Context(), method, path, bytes.NewReader(raw))
	req.Header = header.Clone()
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	w.Handler.ServeHTTP(rec, req)
	return Answer{T: w.T, Status: rec.Code, Body: rec.Body.Bytes(), Header: rec.Header()}
}

func (a Answer) Is(status int) {
	a.T.Helper()
	if a.Status != status {
		a.T.Fatalf("status = %d, want %d: %s", a.Status, status, a.Body)
	}
}

// Into checks the status and reads the body.
func (a Answer) Into(status int, v any) {
	a.T.Helper()
	a.Is(status)
	err := json.Unmarshal(a.Body, v)
	if err != nil {
		a.T.Fatalf("%v: %s", err, a.Body)
	}
}

// Problem checks the answer is the problem with this status and slug.
func (a Answer) Problem(status int, slug string) {
	a.T.Helper()
	var p struct{ Type string }
	a.Into(status, &p)
	if got := strings.TrimPrefix(p.Type, url+"/problems/"); got != slug {
		a.T.Fatalf("problem = %s, want %s: %s", got, slug, a.Body)
	}
}

// ID is the ID of what a request made.
func (a Answer) ID() string {
	a.T.Helper()
	var out struct{ ID string }
	a.Into(http.StatusCreated, &out)
	return out.ID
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
func (w *API) AuditLog(who uuid.UUID, path string) (list models.AuditEntryList) {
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
func (w *API) Join(place string, who uuid.UUID, role models.Role) {
	w.T.Helper()
	kind, id, _ := strings.Cut(strings.TrimPrefix(place, "/"), "s/")
	_, err := w.Pool.Exec(w.T.Context(), `INSERT INTO members (`+kind+`_id, user_id, role) VALUES ($1, $2, $3)`, id, who, role)
	if err != nil {
		w.T.Fatal(err)
	}
}

// Joined is a new person who is somewhere.
func (w *API) Joined(place string, role models.Role) uuid.UUID {
	w.T.Helper()
	who := uuid.NewV7()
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
