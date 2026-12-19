package payssage

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMeasurePayssageSDKConnPool(t *testing.T) {
	var newConns atomic.Int64
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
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

	client := New(Config{BaseURL: srv.URL, APIKey: "test-key"})
	defer func() { _ = client.Close() }()

	t0 := time.Now()
	for range 5 {
		var wg sync.WaitGroup
		for range 32 {
			wg.Go(func() {
				var out list[Wallet]
				_ = client.do(context.Background(), http.MethodGet, "/wallets", nil, &out)
			})
		}
		wg.Wait()
	}
	opened := newConns.Load()
	fmt.Printf("PAYSSAGE_SDK_CONN_POOL | waves=5x32 (160 reqs) | new_tcp_conns=%d | total=%v\n", opened, time.Since(t0))
	if opened > 40 {
		t.Fatalf("expected pooled keep-alive reuse (<=40 conns across 160 reqs), got %d", opened)
	}
}
