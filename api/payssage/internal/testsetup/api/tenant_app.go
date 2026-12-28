package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// tenantApp is an app that uses Payssage: it keeps the webhooks it gets.
type tenantApp struct {
	URL string

	mu   sync.Mutex
	got  []Object
	fail bool
}

func newTenantApp(t *testing.T) *tenantApp {
	t.Helper()
	a := &tenantApp{}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.fail {
			rw.WriteHeader(http.StatusInternalServerError)
			return
		}
		var event Object
		_ = json.NewDecoder(r.Body).Decode(&event)
		a.got = append(a.got, event)
	}))
	t.Cleanup(srv.Close)
	a.URL = srv.URL + "/hook"
	return a
}

// Events are the types of the events about payments received so far, in order.
func (a *tenantApp) Events() []string { return a.EventsAbout(false) }

func (a *tenantApp) EventsAbout(sellers bool) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	types := make([]string, 0, len(a.got))
	for _, e := range a.got {
		kind := e["event_type"].(string)
		if strings.HasPrefix(kind, "seller.") == sellers {
			types = append(types, kind)
		}
	}
	return types
}

func (a *tenantApp) Failing(on bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.fail = on
}

// Last is the newest event received.
func (a *tenantApp) Last() Object {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.got) == 0 {
		return nil
	}
	return a.got[len(a.got)-1]
}
