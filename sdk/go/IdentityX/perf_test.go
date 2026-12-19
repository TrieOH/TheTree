package idx

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
)

func TestMeasureSDKPerf(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	kid := uuid.New().String()
	jwks := JWKS{Keys: []JWK{{Kty: "OKP", Crv: "Ed25519", X: base64.RawURLEncoding.EncodeToString(pub), Kid: kid}}}

	var slowJWKS atomic.Bool
	var newConns atomic.Int64

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/jwks.json" {
			if slowJWKS.Load() {
				time.Sleep(60 * time.Millisecond)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(jwks)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[]}`))
	}))
	srv.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateNew {
			newConns.Add(1)
		}
	}
	srv.Start()
	defer srv.Close()

	projectID := uuid.New()
	client, err := NewClient(Config{BaseURL: srv.URL, APIKey: "test-key", ProjectID: projectID})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer func() { _ = client.Close() }()

	// Warm JWKS cache.
	_, err = client.Tokens.GetJWKS(context.Background(), false)
	if err != nil {
		t.Fatalf("warm GetJWKS: %v", err)
	}

	tok := jwt.NewWithClaims(jwt.SigningMethodEdDSA, &AccessClaims{
		Issuer:    DefaultIssuer,
		Audience:  jwt.ClaimStrings{projectID.String()},
		ID:        uuid.New().String(),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		Sub:       AccessSub{ID: uuid.New(), Type: "human"},
	})
	tok.Header["kid"] = kid
	validToken, err := tok.SignedString(priv)
	if err != nil {
		t.Fatalf("SignedString: %v", err)
	}

	// 1) Measure concurrent valid VerifyAccessToken latency while a forced JWKS refresh (60ms) is in flight.
	slowJWKS.Store(true)
	refreshStarted := make(chan struct{})
	refreshDone := make(chan struct{})
	go func() {
		close(refreshStarted)
		_, _ = client.Tokens.GetJWKS(context.Background(), true)
		close(refreshDone)
	}()
	<-refreshStarted
	time.Sleep(5 * time.Millisecond) // ensure refresh is in-flight

	const readers = 32
	durs := make([]time.Duration, readers)
	var wg sync.WaitGroup
	for i := range readers {
		wg.Go(func() {
			t0 := time.Now()
			_, vErr := client.Tokens.VerifyAccessToken(context.Background(), validToken)
			if vErr != nil {
				t.Errorf("VerifyAccessToken: %v", vErr)
			}
			durs[i] = time.Since(t0)
		})
	}
	wg.Wait()
	<-refreshDone
	slowJWKS.Store(false)

	slices.Sort(durs)
	var sum time.Duration
	for _, d := range durs {
		sum += d
	}
	p99 := durs[readers*99/100]
	fmt.Printf("SDK_JWKS_CONTENTION | readers=%d | avg=%v | p50=%v | p99=%v | max=%v\n",
		readers, sum/readers, durs[readers/2], p99, durs[readers-1])
	if p99 > 30*time.Millisecond {
		t.Fatalf("concurrent VerifyAccessToken stalled on JWKS refresh: p99=%v", p99)
	}

	// 2) Measure TCP connection reuse under 5 waves of 32 concurrent HTTP requests.
	newConns.Store(0)
	t0 := time.Now()
	for range 5 {
		var cwg sync.WaitGroup
		for range 32 {
			cwg.Go(func() {
				var out struct {
					Items []any `json:"items"`
				}
				_, _ = client.http.R().SetContext(context.Background()).SetResult(&out).Get("/actors")
			})
		}
		cwg.Wait()
	}
	elapsed := time.Since(t0)
	opened := newConns.Load()
	fmt.Printf("SDK_CONN_POOL | waves=5x32 (160 reqs) | new_tcp_conns=%d | total=%v\n", opened, elapsed)
	if opened > 40 {
		t.Fatalf("expected pooled keep-alive reuse (<=40 conns across 160 reqs), got %d", opened)
	}
}

func BenchmarkVerifyAccessTokenHot(b *testing.B) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		b.Fatalf("GenerateKey: %v", err)
	}
	kid := uuid.New().String()
	jwks := JWKS{Keys: []JWK{{Kty: "OKP", Crv: "Ed25519", X: base64.RawURLEncoding.EncodeToString(pub), Kid: kid}}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jwks)
	}))
	defer srv.Close()

	projectID := uuid.New()
	client, err := NewClient(Config{BaseURL: srv.URL, APIKey: "k", ProjectID: projectID})
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = client.Close() }()

	tok := jwt.NewWithClaims(jwt.SigningMethodEdDSA, &AccessClaims{
		Issuer:    DefaultIssuer,
		Audience:  jwt.ClaimStrings{projectID.String()},
		ID:        uuid.New().String(),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		Sub:       AccessSub{ID: uuid.New(), Type: "human"},
	})
	tok.Header["kid"] = kid
	signed, err := tok.SignedString(priv)
	if err != nil {
		b.Fatal(err)
	}
	_, err = client.Tokens.VerifyAccessToken(context.Background(), signed)
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_, err := client.Tokens.VerifyAccessToken(context.Background(), signed)
		if err != nil {
			b.Fatal(err)
		}
	}
}
