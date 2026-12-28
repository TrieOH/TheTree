package mercado_pago_provider

import (
	"bytes"
	"cmp"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"uuid"

	"payssage/gen/db"
	"payssage/models"

	"github.com/TrieOH/ts/kit/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
	"resty.dev/v3"
)

// reply is one answer of the local MercadoPago: a status and a JSON body,
// or, with drop, a connection closed before any answer (a network failure).
type reply struct {
	status int
	body   string
	drop   bool
	during func() // runs before the answer, for what happens meanwhile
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

	if rep.during != nil {
		rep.during()
	}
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

// mpDB is a real database, with only what the test saved in it.
type mpDB struct {
	*db.DB

	t    *testing.T
	pool *pgxpool.Pool
}

func newDB(t *testing.T, sellers ...*models.Seller) *mpDB {
	t.Helper()
	pool := testdb.Postgres(t, "../../../db/migrations")
	queries := &mpDB{DB: db.NewDB(pool), t: t, pool: pool}
	for _, seller := range sellers {
		queries.addSeller(seller)
	}
	return queries
}

func (queries *mpDB) exec(sql string, args ...any) {
	queries.t.Helper()
	_, err := queries.pool.Exec(queries.t.Context(), sql, args...)
	if err != nil {
		queries.t.Fatal(err)
	}
}

// addSeller saves a seller connected to the test's app, and their wallet.
func (queries *mpDB) addSeller(s *models.Seller) {
	queries.t.Helper()
	queries.exec(`INSERT INTO wallets (id, owner_id, name) VALUES ($1, $1, 'w') ON CONFLICT DO NOTHING`, s.WalletID)
	queries.exec(`INSERT INTO sellers (id, wallet_id, provider) VALUES ($1, $2, $3)`, s.ID, s.WalletID, s.Provider)
	queries.exec(`INSERT INTO seller_connections (seller_id, sandbox, wallet_id, provider_user_id, credentials, revoked_at) VALUES ($1, false, $2, $3, $4, $5)`,
		s.ID, s.WalletID, cmp.Or(s.ProviderUserID, "mp-1"), s.Credentials, s.RevokedAt)
}

// credentials are the ones saved for a seller.
func (queries *mpDB) credentials(sellerID uuid.UUID) json.RawMessage {
	queries.t.Helper()
	seller, err := queries.GetSeller(queries.t.Context(), db.GetSellerParams{ID: sellerID})
	if err != nil {
		queries.t.Fatal(err)
	}
	return seller.Credentials
}

// replaceCredentials is something else saving a seller's tokens.
func (queries *mpDB) replaceCredentials(sellerID uuid.UUID, credentials json.RawMessage) {
	queries.t.Helper()
	queries.exec(`UPDATE seller_connections SET credentials = $2 WHERE seller_id = $1`, sellerID, credentials)
}

// newProvider is a Provider whose MercadoPago is mp.
func newProvider(t *testing.T, mp *mpServer, queries *mpDB) *Provider {
	t.Helper()
	return &Provider{
		APIURL:     mp.url,
		app:        models.ProviderApp{ClientID: "cid", CollectorSecrets: models.CollectorSecrets{ClientSecret: "csecret"}},
		db:         queries.DB,
		httpClient: resty.New(),
		vault:      testVault(t),
	}
}
