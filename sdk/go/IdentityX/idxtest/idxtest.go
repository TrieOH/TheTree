// Package idxtest is an IdentityX for tests of what uses this SDK. It hands out
// people, signed in for real, and answers for them:
//
//	identityx := idxtest.New(t)
//	// open the backend with identityx.Config()
//	ana := identityx.Person()
//	// send a request with ana.Token()
//
// It starts empty, and always works, unless the test answers something itself
// with Instead.
package idxtest

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

const keyID = "idxtest"

// IdentityX has one project, with the people the test made.
type IdentityX struct {
	URL       string
	ProjectID uuid.UUID

	routes  *http.ServeMux
	instead *http.ServeMux // of routes
	key     ed25519.PrivateKey

	mu     sync.Mutex
	people map[uuid.UUID]*Person
	tokens map[string]*Person
}

// New starts an IdentityX that lasts until the test ends.
func New(tb testing.TB) *IdentityX {
	tb.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		tb.Fatalf("idxtest: %v", err)
	}
	i := &IdentityX{
		ProjectID: uuid.NewV7(), routes: http.NewServeMux(), instead: http.NewServeMux(), key: key,
		people: map[uuid.UUID]*Person{}, tokens: map[string]*Person{},
	}
	project := "/projects/" + i.ProjectID.String()
	i.routes.HandleFunc("GET /.well-known/jwks.json", i.keys)
	i.routes.HandleFunc("GET "+project+"/actors/{actor}", i.actor)
	i.routes.HandleFunc("POST "+project+"/actors:batch", i.actors)
	i.routes.HandleFunc("POST /auth/deactivate", i.deactivate)
	server := httptest.NewServer(i)
	tb.Cleanup(server.Close)
	i.URL = server.URL
	return i
}

// Config is what a client needs to use it.
func (i *IdentityX) Config() idx.Config {
	return idx.Config{BaseURL: i.URL, APIKey: "idxtest", ProjectID: i.ProjectID, Issuer: idx.DefaultIssuer}
}

// Instead answers some requests in its place, like when it's down. pattern is a
// http.ServeMux's:
//
//	identityx.Instead("POST /auth/deactivate", func(w http.ResponseWriter, _ *http.Request) {
//		w.WriteHeader(http.StatusBadGateway)
//	})
func (i *IdentityX) Instead(pattern string, answer http.HandlerFunc) {
	i.instead.HandleFunc(pattern, answer)
}

func (i *IdentityX) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_, pattern := i.instead.Handler(r)
	if pattern != "" {
		i.instead.ServeHTTP(w, r)
		return
	}
	i.routes.ServeHTTP(w, r)
}

// Person makes somebody new, with a verified address.
func (i *IdentityX) Person() *Person { return i.PersonAt(rand.Text()[:8] + "@people.test") }

// PersonAt is Person with an address.
func (i *IdentityX) PersonAt(email string) *Person {
	now := time.Now()
	p := &Person{ID: uuid.NewV7(), Email: strings.ToLower(email), identityx: i, created: now, verified: &now}
	i.mu.Lock()
	defer i.mu.Unlock()
	i.people[p.ID] = p
	return p
}

func (i *IdentityX) keys(w http.ResponseWriter, _ *http.Request) {
	public := i.key.Public().(ed25519.PublicKey) //nolint:forcetypeassert // it's always one
	answer(w, idx.JWKS{Keys: []idx.JWK{{
		Kty: "OKP", Crv: "Ed25519", Alg: jwt.SigningMethodEdDSA.Alg(), Use: "sig", Kid: keyID,
		X: base64.RawURLEncoding.EncodeToString(public),
	}}})
}

// actor finds somebody by ID, or by address.
func (i *IdentityX) actor(w http.ResponseWriter, r *http.Request) {
	i.mu.Lock()
	defer i.mu.Unlock()
	email, byEmail := strings.CutSuffix(r.PathValue("actor"), ":by_email")
	for _, p := range i.people {
		if byEmail && strings.EqualFold(p.Email, email) || !byEmail && p.ID.String() == r.PathValue("actor") {
			answer(w, p.actor())
			return
		}
	}
	http.NotFound(w, r)
}

func (i *IdentityX) actors(w http.ResponseWriter, r *http.Request) {
	var asked struct {
		IDs []uuid.UUID `json:"actor_ids"`
	}
	err := json.NewDecoder(r.Body).Decode(&asked)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	found := make([]idx.Actor, 0, len(asked.IDs))
	for _, id := range asked.IDs {
		if p, ok := i.people[id]; ok {
			found = append(found, p.actor())
		}
	}
	answer(w, map[string]any{"items": found})
}

func (i *IdentityX) deactivate(w http.ResponseWriter, r *http.Request) {
	i.mu.Lock()
	p, ok := i.tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	i.mu.Unlock()
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	p.Close()
	w.WriteHeader(http.StatusNoContent)
}

func answer(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}
