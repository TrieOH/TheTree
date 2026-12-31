package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// FakeDNS answers over HTTPS, as Cloudflare's does. It has only the records a
// test gives it.
type FakeDNS struct {
	mu   sync.Mutex
	txt  map[string][]string
	down bool
	url  string
}

func newFakeDNS(t *testing.T) *FakeDNS {
	t.Helper()
	d := &FakeDNS{txt: map[string][]string{}}
	srv := httptest.NewServer(d)
	t.Cleanup(srv.Close)
	d.url = srv.URL
	return d
}

// TXT makes these the TXT records of a name, instead of the ones it had.
func (d *FakeDNS) TXT(name string, values ...string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.txt[name] = values
}

// Down makes it stop answering.
func (d *FakeDNS) Down() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.down = true
}

func (d *FakeDNS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.down {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	type record struct {
		Type int    `json:"type"`
		Data string `json:"data"`
	}
	var answer []record
	for _, value := range d.txt[r.URL.Query().Get("name")] {
		answer = append(answer, record{Type: 16, Data: `"` + value + `"`})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"Status": 0, "Answer": answer})
}
