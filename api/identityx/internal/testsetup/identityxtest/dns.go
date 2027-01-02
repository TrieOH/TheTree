package identityxtest

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"

	"IdentityX/internal/app"
	"IdentityX/models"
)

// DNS answers for the DNS in one test, over HTTPS as Cloudflare's does. It has
// only the records the test adds.
type DNS struct {
	mu      sync.Mutex
	records []models.DomainRecord
	down    bool
}

// WithDNS starts the app again with some settings, over a DNS of the test's. It
// comes first: whoever is signed in still asks the app from before.
func (s *Suite) WithDNS(cfg app.Config) *DNS {
	s.Helper()
	d := &DNS{}
	server := httptest.NewServer(http.HandlerFunc(d.answer))
	s.Cleanup(server.Close)
	cfg.DomainDoHURL = server.URL
	s.DeployApp(s.App(cfg))
	return d
}

// Add publishes a record, like the one a project asks for.
func (d *DNS) Add(record models.DomainRecord) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.records = append(d.records, record)
}

// Remove takes a record away.
func (d *DNS) Remove(record models.DomainRecord) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.records = slices.DeleteFunc(d.records, func(r models.DomainRecord) bool { return r == record })
}

// Down makes it stop answering, until Up.
func (d *DNS) Down() { d.set(true) }

// Up makes it answer again.
func (d *DNS) Up() { d.set(false) }

func (d *DNS) set(down bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.down = down
}

func (d *DNS) answer(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.down {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	var found []map[string]any
	for _, record := range d.records {
		if record.Name == r.URL.Query().Get("name") {
			found = append(found, map[string]any{"type": 16, "data": `"` + record.Value + `"`}) // 16 is TXT
		}
	}
	answer(w, map[string]any{"Status": 0, "Answer": found})
}
