package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	spec "payssage"
	"payssage/internal/app/errmap"
	"payssage/internal/config"
	"payssage/internal/fakes/mercadopago"
	"payssage/internal/fakes/script"
	"payssage/internal/fakes/stripe"
	"payssage/internal/features/intents"
	"payssage/internal/problems"
	"payssage/internal/seal"
	"payssage/internal/sqlc"
	"payssage/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpserver"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/openapispec"
	"github.com/TrieOH/ts/kit/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
)

// world is the whole of Payssage over a test database, talking HTTP to a fake
// MercadoPago and to an app that receives its webhooks. Nothing in Payssage
// is replaced: only what's outside of it.
type world struct {
	t          *testing.T
	pool       *pgxpool.Pool
	handler    http.Handler
	jobs       *testJobs
	mp         *mercadopago.Server
	stripe     *stripe.Server
	app        *tenantApp
	mail       *mailbox
	closed     sync.Map                             // accounts closed in IdentityX, and when
	identityX  func(http.ResponseWriter, uuid.UUID) // answers for it, when set
	owner      uuid.UUID
	unverified uuid.UUID // who has an address nobody checked
	univents   uuid.UUID // the wallet that gets Univents' events
	shops      int64

	mu    sync.Mutex
	hooks []script.Webhook // sent by the fake, not delivered yet
}

func newWorld(t *testing.T) *world {
	t.Helper()
	pool := testdb.Postgres(t, "../../db/migrations")
	database.UseConstraints(problems.Constraints())
	ops, err := openapispec.Operations(spec.OpenAPISpec)
	if err != nil {
		t.Fatal(err)
	}
	httpserver.UseProblems(problems.Mapper(errmap.Problem), "http://payssage.test")
	httpserver.UseOperationProblems(ops, true)

	w := &world{t: t, pool: pool, jobs: &testJobs{}, owner: uuid.NewV7(), univents: uuid.NewV7(), app: newTenantApp(t)}
	w.mp = mercadopago.New(mercadopago.App{
		ClientID: "app", ClientSecret: "app-secret", WebhookURL: "/webhooks/mercadopago", WebhookSecret: "hook-secret",
	})
	w.mp.OnWebhook = func(h script.Webhook) {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.hooks = append(w.hooks, h)
	}
	w.stripe = stripe.New("http://stripe.test")
	w.stripe.OnWebhook = w.mp.OnWebhook
	stripeAPI := httptest.NewServer(w.stripe)
	t.Cleanup(stripeAPI.Close)
	provider := httptest.NewServer(w.mp)
	t.Cleanup(provider.Close)

	univents := sha256.Sum256([]byte(w.owner.String()))
	// Payssage calls itself for the sandbox, so it needs a real address.
	self := httptest.NewUnstartedServer(nil)
	_, port, _ := net.SplitHostPort(self.Listener.Addr().String())
	cfg := config.Config{
		AppName: "payssage", APIURL: "http://payssage.test", Port: port,
		EncryptionKey:     strings.Repeat("ab", 32),
		UniventsWalletID:  w.univents,
		UniventsKeySHA256: hex.EncodeToString(univents[:]),
		TestMode:          true, WebhookTrustedHosts: "127.0.0.1",
		MpClientID: "app", MpClientSecret: "app-secret", MpWebhookSecret: "hook-secret",
		MpRedirectURI: "https://payssage.test/callback/mercadopago", MpAPIURL: provider.URL, MpAuthURL: provider.URL,
		StripeAPIURL: stripeAPI.URL, StripeConnectURL: stripeAPI.URL,
	}
	cfg.AppURL = "https://app.payssage.test"
	mailbox, sender := newMailbox(t)
	people, address := w.newPeople()
	cfg.IdentityX = identityx.Config{URL: address, APIKey: "key", ProjectID: uuid.NewV7()}
	w.mail = mailbox
	mux, handler := httpserver.NewRouter(httpserver.Config{
		AppName: "payssage", CorsAllowedOrigins: "http://localhost", RateLimit: httpserver.RateLimit{Disabled: true},
	})
	deps := &backend.Deps{
		DB: pool, Tx: database.NewPGXTxRunner(pool), Jobs: w.jobs,
		Email: sender,
		IDX:   &backend.IdentityX{Client: people, Auth: httpserver.Authenticators{JWT: actor, APIKey: actor}.Primitives()},
	}
	err = mount(cfg, deps, mux, func(p httpserver.Primitives) (chains, error) { return httpserver.Chains(ops, p) })
	if err != nil {
		t.Fatal(err)
	}
	w.handler = handler
	self.Config.Handler = handler
	self.Start()
	t.Cleanup(self.Close)
	return w
}

// actor signs in whoever the credential names: in these tests a token is just
// the actor's ID.
func actor(ctx context.Context, token string) (context.Context, error) {
	id, err := uuid.Parse(token)
	if err != nil {
		return ctx, &idx.InvalidTokenError{Cause: err}
	}
	return idx.WithIdentity(ctx, &idx.Identity{Sub: idx.Subject{ID: id}}), nil
}

type answer struct {
	t      *testing.T
	Status int
	Body   []byte
	Header http.Header
}

// call sends a request as the wallet's owner.
func (w *world) call(method, path string, body any) answer {
	w.t.Helper()
	return w.callAs(w.owner.String(), method, path, body)
}

func (w *world) callAs(token, method, path string, body any) answer {
	w.t.Helper()
	return w.send(method, path, body, http.Header{"Authorization": {"Bearer " + token}})
}

func (w *world) send(method, path string, body any, header http.Header) answer {
	w.t.Helper()
	raw, ok := body.([]byte)
	if !ok && body != nil {
		var err error
		raw, err = json.Marshal(body)
		if err != nil {
			w.t.Fatal(err)
		}
	}
	req := httptest.NewRequestWithContext(w.t.Context(), method, path, bytes.NewReader(raw))
	req.Header = header.Clone()
	if req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	w.handler.ServeHTTP(rec, req)
	return answer{t: w.t, Status: rec.Code, Body: rec.Body.Bytes(), Header: rec.Header()}
}

// into checks the status and reads the body.
func (a answer) into(status int, v any) {
	a.t.Helper()
	a.is(status)
	err := json.Unmarshal(a.Body, v)
	if err != nil {
		a.t.Fatalf("%v: %s", err, a.Body)
	}
}

func (a answer) is(status int) {
	a.t.Helper()
	if a.Status != status {
		a.t.Fatalf("status = %d, want %d: %s", a.Status, status, a.Body)
	}
}

// problem checks the answer is the problem with this status and slug.
func (a answer) problem(status int, slug string) {
	a.t.Helper()
	var p struct{ Type string }
	a.into(status, &p)
	if got := strings.TrimPrefix(p.Type, "http://payssage.test/problems/"); got != slug {
		a.t.Fatalf("problem = %s, want %s: %s", got, slug, a.Body)
	}
}

type object = map[string]any

func (w *world) id(a answer) string {
	w.t.Helper()
	var out struct{ ID string }
	a.into(http.StatusCreated, &out)
	return out.ID
}

// shop is a wallet with a fee of 5%, a connected seller and an app listening
// for webhooks: what most tests start from.
type shop struct {
	wallet, seller string
}

func (w *world) newShop() shop {
	w.t.Helper()
	s := shop{wallet: w.id(w.call("POST", "/wallets", object{"name": uuid.New().String()}))}
	w.newCollector(s.wallet, "client-"+s.wallet)
	w.call("PATCH", "/wallets/"+s.wallet+"/fee", object{"fee_bps": 500}).is(http.StatusNoContent)
	// Each shop has its own account: connecting one again kills its tokens.
	w.shops++
	s.seller = w.connect(s.wallet, 9000000001+w.shops)
	w.listen(s.wallet)
	return s
}

// univentsWallet is our own wallet, which has no collector of its own yet: its
// app is still in the settings.
func (w *world) univentsWallet() shop {
	w.t.Helper()
	_, err := w.pool.Exec(w.t.Context(), `INSERT INTO wallets (id, owner_id, name, fee_bps) VALUES ($1, $2, 'univents', 500)`, w.univents, w.owner)
	if err != nil {
		w.t.Fatal(err)
	}
	s := shop{wallet: w.univents.String()}
	w.listen(s.wallet)
	s.seller = w.connect(s.wallet, 9000000077)
	return s
}

// newCollector is a client's own MercadoPago app, set up the way a person
// would: the app at the provider, then the collector, then its webhook address
// back in the app.
func (w *world) newCollector(wallet, clientID string) (c models.Collector) {
	w.t.Helper()
	app := mercadopago.App{
		ClientID: clientID, ClientSecret: "secret-of-" + clientID, WebhookSecret: "hook-of-" + clientID,
		RedirectURI: "https://payssage.test/callback/mercadopago",
	}
	w.mp.AddApp(app)
	w.call("POST", "/wallets/"+wallet+"/collectors", object{
		"provider": "mercadopago", "name": clientID, "client_id": app.ClientID, "client_secret": app.ClientSecret, "webhook_secret": app.WebhookSecret,
	}).into(http.StatusCreated, &c)
	app.WebhookURL = strings.TrimPrefix(c.WebhookURL, "http://payssage.test")
	w.mp.AddApp(app)
	return c
}

// listen registers the tenant app's webhook endpoint on a wallet.
func (w *world) listen(wallet string) {
	w.t.Helper()
	w.call("POST", "/wallets/"+wallet+"/webhooks/endpoints", object{"name": "app", "url": w.app.url}).is(http.StatusCreated)
}

// connect takes a seller through the provider's consent and back.
func (w *world) connect(wallet string, account int64) (sellerID string) {
	w.t.Helper()
	return w.connectAs(shop{wallet: wallet}, "", account)
}

// connectAs connects a seller the wallet already has, or a new one.
func (w *world) connectAs(s shop, seller string, account int64) (sellerID string) {
	w.t.Helper()
	body := object{"flow": "seller", "wallet_id": s.wallet, "final_redirect_url": "https://app.test/done"}
	if seller != "" {
		body["seller_id"] = seller
	}
	var consent string
	w.call("POST", "/providers/mercadopago/connect", body).into(http.StatusOK, &consent)
	_, state, _ := strings.Cut(consent, "state=")
	var back string
	w.send("GET", "/providers/mercadopago/callback?code="+w.mp.Approve(account)+"&state="+state, nil, http.Header{}).
		into(http.StatusOK, &back)
	return w.sellerOf(s.wallet, strconv.FormatInt(account, 10))
}

// sellerOf is the wallet's seller for a provider account.
func (w *world) sellerOf(wallet, account string) string {
	w.t.Helper()
	for _, seller := range w.sellers(wallet) {
		if seller.ProviderUserID == account {
			return seller.ID.String()
		}
	}
	w.t.Fatalf("account %s is not a seller", account)
	return ""
}

func (w *world) sellers(wallet string) []models.Seller {
	w.t.Helper()
	var list struct{ Items []models.Seller }
	w.call("GET", "/wallets/"+wallet+"/sellers", nil).into(http.StatusOK, &list)
	return list.Items
}

// receive delivers the webhooks the fake has sent so far, and runs the jobs
// they queue.
func (w *world) receive() {
	w.t.Helper()
	w.mu.Lock()
	hooks := w.hooks
	w.hooks = nil
	w.mu.Unlock()
	for _, h := range hooks {
		w.send("POST", h.URL, h.Body, h.Header).is(http.StatusNoContent)
	}
	w.jobs.run(w.t)
}

// tenantApp is an app that uses Payssage: it keeps the webhooks it gets.
type tenantApp struct {
	url string

	mu   sync.Mutex
	got  []object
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
		var event object
		_ = json.NewDecoder(r.Body).Decode(&event)
		a.got = append(a.got, event)
	}))
	t.Cleanup(srv.Close)
	a.url = srv.URL + "/hook"
	return a
}

// events are the types of the events about payments received so far, in order.
func (a *tenantApp) events() []string { return a.eventsAbout(false) }

func (a *tenantApp) eventsAbout(sellers bool) []string {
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

// testJobs keeps the queued jobs until a test runs them.
type testJobs struct {
	mu       sync.Mutex
	registry *libjobs.Registry
	queue    []queuedJob
}

type queuedJob struct {
	libjobs.Envelope

	after time.Duration
}

func (j *testJobs) Enqueue(ctx context.Context, job libjobs.Job) error {
	return j.EnqueueAfter(ctx, job, 0)
}

func (j *testJobs) EnqueueAfter(ctx context.Context, job libjobs.Job, after time.Duration) error {
	if after > libjobs.MaxDelay {
		return libjobs.ErrDelayTooLong
	}
	env, err := libjobs.Encode(ctx, job)
	j.mu.Lock()
	defer j.mu.Unlock()
	j.queue = append(j.queue, queuedJob{Envelope: env, after: after})
	return err
}

func (j *testJobs) Serve(r *libjobs.Registry, _ ...libjobs.Periodic) { j.registry = r }
func (j *testJobs) Served() bool                                     { return true }
func (j *testJobs) Handler() http.Handler                            { return nil }

// take removes the queued jobs that are due now, or also the delayed ones of
// the given kinds.
func (j *testJobs) take(delayed ...string) (due []queuedJob) {
	j.mu.Lock()
	defer j.mu.Unlock()
	var rest []queuedJob
	for _, job := range j.queue {
		if job.after == 0 || strings.Contains(strings.Join(delayed, " "), job.Kind) {
			due = append(due, job)
		} else {
			rest = append(rest, job)
		}
	}
	j.queue = rest
	return due
}

// run works through the jobs that are due, and the ones they queue. The
// delayed ones of the given kinds run once.
func (j *testJobs) run(t *testing.T, delayed ...string) {
	t.Helper()
	for due := j.take(delayed...); len(due) > 0; due = j.take() {
		for _, job := range due {
			err := j.registry.Dispatch(t.Context(), job.Envelope)
			if errors.Is(err, libjobs.ErrUnknownKind) {
				t.Fatal(err)
			}
		}
	}
}

func (w *world) intentsRepo() *intents.Repo { return intents.NewRepo(sqlc.New(w.pool)) }

func (w *world) runJob(job libjobs.Job) {
	w.t.Helper()
	err := w.jobs.Enqueue(w.t.Context(), job)
	if err != nil {
		w.t.Fatal(err)
	}
	w.jobs.run(w.t)
}

func (a *tenantApp) failing(on bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.fail = on
}

// last is the newest event received.
func (a *tenantApp) last() object {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.got) == 0 {
		return nil
	}
	return a.got[len(a.got)-1]
}

// sellerToken is a seller's access token, as the provider knows it.
func (w *world) sellerToken(seller string) string {
	w.t.Helper()
	vault, err := seal.NewVault(strings.Repeat("ab", 32))
	if err != nil {
		w.t.Fatal(err)
	}
	var stored json.RawMessage
	err = w.pool.QueryRow(w.t.Context(), `SELECT credentials FROM seller_connections WHERE seller_id = $1 AND NOT sandbox`, seller).Scan(&stored)
	if err != nil {
		w.t.Fatal(err)
	}
	var creds models.MercadoPagoCredentials
	err = vault.Open(stored, &creds)
	if err != nil {
		w.t.Fatal(err)
	}
	return creds.AccessToken
}
