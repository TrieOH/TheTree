package mercado_pago_provider

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"uuid"

	"payssage/errs"
	"payssage/internal/config"
	"payssage/models"
	"payssage/ports"

	"github.com/TrieOH/ts/kit/database"
	"github.com/ovechkin-dm/mockio/v2/mock"

	"resty.dev/v3"
)

// reply is one answer of the local MercadoPago: a status and a JSON body,
// or, with drop, a connection closed before any answer (a network failure).
type reply struct {
	status int
	body   string
	drop   bool
}

func ok(body string) reply      { return reply{status: http.StatusOK, body: body} }
func created(body string) reply { return reply{status: http.StatusCreated, body: body} }

// request is what payssage sent to the local MercadoPago.
type request struct {
	method string
	path   string
	header http.Header
	body   map[string]any // JSON numbers kept as json.Number, so "50.00" stays exact
}

// mpServer is MercadoPago's API on an httptest server. Each path answers
// with its replies in order, the last one repeating; paths without their
// own replies use the default ones. Every request is recorded.
type mpServer struct {
	url string

	mu       sync.Mutex
	replies  map[string][]reply // by path; "" is the default
	served   map[string]int
	requests []request
}

func newMP(t *testing.T, replies ...reply) *mpServer {
	t.Helper()
	s := &mpServer{replies: map[string][]reply{"": replies}, served: map[string]int{}}
	srv := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(srv.Close)
	s.url = srv.URL
	return s
}

// on gives a path its own replies.
func (s *mpServer) on(path string, replies ...reply) *mpServer {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.replies[path] = replies
	return s
}

func (s *mpServer) serve(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	_ = dec.Decode(&body)

	s.mu.Lock()
	s.requests = append(s.requests, request{method: r.Method, path: r.URL.Path, header: r.Header.Clone(), body: body})
	key := r.URL.Path
	if _, ok := s.replies[key]; !ok {
		key = ""
	}
	replies := s.replies[key]
	rep := reply{status: http.StatusNotFound, body: `{"message":"no reply scripted"}`}
	if len(replies) > 0 {
		rep = replies[min(s.served[key], len(replies)-1)]
	}
	s.served[key]++
	s.mu.Unlock()

	if rep.drop {
		conn, _, err := http.NewResponseController(w).Hijack()
		if err == nil {
			_ = conn.Close()
		}
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(rep.status)
	_, _ = io.WriteString(w, rep.body)
}

// to is every request sent to path, in order.
func (s *mpServer) to(path string) []request {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []request
	for _, r := range s.requests {
		if r.path == path {
			out = append(out, r)
		}
	}
	return out
}

// all is every request, in order.
func (s *mpServer) all() []request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]request(nil), s.requests...)
}

// last is the only request the test expects, failing the test otherwise.
func (s *mpServer) last(t *testing.T) request {
	t.Helper()
	reqs := s.all()
	if len(reqs) != 1 {
		t.Fatalf("want one request to MercadoPago, got %d", len(reqs))
	}
	return reqs[0]
}

// deps are a Provider's repos. Nil ones are Mockio mocks with nothing
// stubbed.
type deps struct {
	intents    ports.IntentRepo
	collectors ports.CollectorRepo
	sellers    ports.SellerRepo
	wallets    ports.WalletRepo
}

// newProvider is a Provider whose MercadoPago is mp.
func newProvider(t *testing.T, mp *mpServer, d deps) *Provider {
	t.Helper()
	ctrl := mock.NewMockController(t)
	if d.intents == nil {
		d.intents = mock.Mock[ports.IntentRepo](ctrl)
	}
	if d.collectors == nil {
		d.collectors = mock.Mock[ports.CollectorRepo](ctrl)
	}
	if d.sellers == nil {
		d.sellers = mock.Mock[ports.SellerRepo](ctrl)
	}
	if d.wallets == nil {
		d.wallets = mock.Mock[ports.WalletRepo](ctrl)
	}
	return &Provider{
		cfg:        config.MercadoPagoConfig{MpAccessToken: "TEST_ACCESS_TOKEN", MpClientID: "cid", MpClientSecret: "csecret", MpAPIURL: mp.url},
		intents:    d.intents,
		collectors: d.collectors,
		sellers:    d.sellers,
		wallets:    d.wallets,
		httpClient: resty.New(),
		vault:      testVault(t),
	}
}

// sellerRepo answers GetByID with seller, or not found when it is nil.
func sellerRepo(t *testing.T, seller *models.Seller) ports.SellerRepo {
	t.Helper()
	sellers := mock.Mock[ports.SellerRepo](mock.NewMockController(t))
	if seller == nil {
		_ = mock.When(sellers.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).
			ThenReturn(nil, &database.NotFoundError{Named: errs.ErrSellerNotFound})
		return sellers
	}
	_ = mock.When(sellers.GetByID(mock.AnyContext(), mock.Equal(seller.ID))).ThenReturn(seller, nil)
	return sellers
}

// walletRepo answers GetByID with wallet, or not found when it is nil.
func walletRepo(t *testing.T, wallet *models.Wallet) ports.WalletRepo {
	t.Helper()
	wallets := mock.Mock[ports.WalletRepo](mock.NewMockController(t))
	if wallet == nil {
		_ = mock.When(wallets.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).
			ThenReturn(nil, &database.NotFoundError{Named: errs.ErrWalletNotFound})
		return wallets
	}
	_ = mock.When(wallets.GetByID(mock.AnyContext(), mock.Equal(wallet.ID))).ThenReturn(wallet, nil)
	return wallets
}
