package idx

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
)

// keyServer is an IdentityX whose signing keys the test changes.
type keyServer struct {
	client *Client

	mu      sync.Mutex
	keys    []JWK
	fetches int
	// answering, when set, runs before each answer.
	answering func()
}

func newKeyServer(t *testing.T) *keyServer {
	t.Helper()
	s := &keyServer{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		s.mu.Lock()
		s.fetches++
		jwks, answering := JWKS{Keys: s.keys}, s.answering
		s.mu.Unlock()
		if answering != nil {
			answering()
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jwks)
	}))
	t.Cleanup(srv.Close)

	client, err := NewClient(Config{BaseURL: srv.URL, APIKey: "test-api-key", ProjectID: uuid.New()})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	s.client = client
	return s
}

// addKey publishes a new key and returns a token it signed.
func (s *keyServer) addKey(t *testing.T) string {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	v := &verifier{client: s.client, priv: priv, kid: uuid.New().String()}
	s.mu.Lock()
	s.keys = append(s.keys, JWK{Kty: "OKP", Crv: "Ed25519", X: base64.RawURLEncoding.EncodeToString(pub), Kid: v.kid})
	s.mu.Unlock()
	return v.sign(t, &AccessClaims{RegisteredClaims: v.registered(), Sub: AccessSub{ID: uuid.New(), Type: HumanActorType}})
}

// forged is a token whose key IdentityX never had.
func (s *keyServer) forged(t *testing.T) string {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	return (&verifier{client: s.client, priv: priv, kid: uuid.New().String()}).sign(t, jwt.RegisteredClaims{})
}

func (s *keyServer) fetched() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fetches
}

func (s *keyServer) accepts(t *testing.T, token string) {
	t.Helper()
	_, err := s.client.Tokens.VerifyAccessToken(context.Background(), token)
	if err != nil {
		t.Fatalf("a good token was refused: %v", err)
	}
}

func (s *keyServer) refuses(t *testing.T, token string) {
	t.Helper()
	_, err := s.client.Tokens.VerifyAccessToken(context.Background(), token)
	if _, ok := errors.AsType[*KeyNotFoundError](err); !ok {
		t.Fatalf("err = %v, want KeyNotFoundError", err)
	}
}

// Forged tokens cost IdentityX one request per cooldown, not one each.
func TestUnknownKey_ForgedTokensShareOneFetch(t *testing.T) {
	s := newKeyServer(t)
	s.accepts(t, s.addKey(t)) // the first fetch

	forged := make([]string, 20)
	for i := range forged {
		forged[i] = s.forged(t)
	}
	var wg sync.WaitGroup
	for _, token := range forged {
		wg.Go(func() { _, _ = s.client.Tokens.VerifyAccessToken(context.Background(), token) })
	}
	wg.Wait()
	s.refuses(t, forged[0])
	if n := s.fetched(); n != 2 {
		t.Errorf("%d fetches, want 2: the first and one for all the forged tokens", n)
	}
}

// A new signing key works at once, and right after the cooldown when a forged
// token used it up just before.
func TestUnknownKey_NewKeyIsFound(t *testing.T) {
	s := newKeyServer(t)
	s.accepts(t, s.addKey(t))
	s.accepts(t, s.addKey(t))

	late := s.addKey(t)
	s.refuses(t, late)
	s.client.Tokens.unknownKeyCooldown = 0 // it passed
	s.accepts(t, late)
}

// A caller that hangs up doesn't stop the fetch it started.
func TestUnknownKey_HangingUpStillFetches(t *testing.T) {
	s := newKeyServer(t)
	s.accepts(t, s.addKey(t))

	ctx, hangUp := context.WithCancel(context.Background())
	s.mu.Lock()
	s.answering = hangUp
	s.mu.Unlock()
	rotated := s.addKey(t)
	_, _ = s.client.Tokens.VerifyAccessToken(ctx, s.forged(t))

	s.accepts(t, rotated) // in the cooldown, so only from that fetch
}

// Tokens with a known key don't wait for a forged token's fetch.
func TestUnknownKey_GoodTokensDontWait(t *testing.T) {
	s := newKeyServer(t)
	good := s.addKey(t)
	s.accepts(t, good)

	started, release := make(chan struct{}), make(chan struct{})
	s.mu.Lock()
	s.answering = func() { close(started); <-release }
	s.mu.Unlock()
	forged, done := s.forged(t), make(chan struct{})
	go func() {
		defer close(done)
		_, _ = s.client.Tokens.VerifyAccessToken(context.Background(), forged)
	}()
	<-started

	accepted := make(chan struct{})
	go func() { defer close(accepted); s.accepts(t, good) }()
	select {
	case <-accepted:
	case <-time.After(5 * time.Second):
		t.Error("a good token waited for a forged one's fetch")
	}
	close(release)
	<-done
}
