// Package api is for tests only: Payssage as app.Build puts it together, over a
// test's database, with fakes of the providers, IdentityX, a mail server and an
// app that uses it. Its tests are in the external test package of the feature
// they are about, because it imports every feature.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"lib/crypto"
	spec "payssage"
	"payssage/gen/problems"
	"payssage/internal/app"
	"payssage/internal/providers/fakes/mercadopago"
	"payssage/internal/providers/fakes/script"
	"payssage/internal/providers/fakes/stripe"
	"payssage/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/backend/backendtest"
	"github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpserver"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
)

// world is the whole of Payssage over a test database, talking HTTP to a fake
// MercadoPago and to an app that receives its webhooks. Nothing in Payssage
// is replaced: only what's outside of it.
type API struct {
	T          *testing.T
	Pool       *pgxpool.Pool
	Handler    http.Handler
	Jobs       *backendtest.Jobs
	MP         *mercadopago.Server
	Stripe     *stripe.Server
	App        *tenantApp
	Mail       *mailbox
	Closed     sync.Map                             // accounts closed in IdentityX, and when
	IdentityX  func(http.ResponseWriter, uuid.UUID) // answers for it, when set
	Owner      uuid.UUID
	Unverified uuid.UUID // who has an address nobody checked
	Unknown    uuid.UUID // IdentityX has no such account
	shops      int64

	Mu    sync.Mutex
	Hooks []script.Webhook // sent by the fake, not delivered yet
}

func New(t *testing.T, settings ...func(*app.Config)) *API {
	t.Helper()
	pool := testdb.Postgres(t, migrations())
	database.UseConstraints(problems.Constraints())

	w := &API{T: t, Pool: pool, Jobs: &backendtest.Jobs{}, Owner: uuid.NewV7(), App: newTenantApp(t)}
	w.MP = mercadopago.New(mercadopago.App{
		ClientID: "app", ClientSecret: "app-secret", WebhookURL: "/webhooks/mercadopago", WebhookSecret: "hook-secret",
	})
	w.MP.OnWebhook = func(h script.Webhook) {
		w.Mu.Lock()
		defer w.Mu.Unlock()
		w.Hooks = append(w.Hooks, h)
	}
	w.Stripe = stripe.New("http://stripe.test")
	w.Stripe.OnWebhook = w.MP.OnWebhook
	stripeAPI := httptest.NewServer(w.Stripe)
	t.Cleanup(stripeAPI.Close)
	provider := httptest.NewServer(w.MP)
	t.Cleanup(provider.Close)

	// Payssage calls itself for the sandbox, so it needs a real address.
	self := httptest.NewUnstartedServer(nil)
	_, port, _ := net.SplitHostPort(self.Listener.Addr().String())
	cfg := app.Config{
		AppName: "payssage", APIURL: "http://payssage.test", Port: port, ClientIPHeader: "none", DisableRateLimit: true, DebugMode: true,
		EncryptionKey: strings.Repeat("ab", 32),
		TestMode:      true, WebhookTrustedHosts: "127.0.0.1",
		MpClientID: "app", MpClientSecret: "app-secret", MpWebhookSecret: "hook-secret",
		MpRedirectURI: "https://payssage.test/callback/mercadopago", MpAPIURL: provider.URL, MpAuthURL: provider.URL,
		StripeAPIURL: stripeAPI.URL, StripeConnectURL: stripeAPI.URL,
	}
	cfg.AppURL = "https://app.payssage.test"
	mailbox, sender := newMailbox(t)
	people, address := w.NewPeople()
	cfg.IdentityX = identityx.Config{URL: address, APIKey: "key", ProjectID: uuid.NewV7()}
	for _, set := range settings {
		set(&cfg)
	}
	w.Mail = mailbox
	handler, closeAll, err := backend.Open(t.Context(), backend.App{
		Name: cfg.AppName, Spec: spec.OpenAPISpec, Operations: problems.Operations, Server: cfg.Server, CORS: cfg.CORS,
		Errors: problems.Mapper(app.Problem), Problems: problems.Docs,
		Modules: []backend.Module{{Name: "test", Open: func(_ context.Context, d *backend.Deps) (backend.Close, error) {
			d.DB, d.Jobs, d.Email = pool, w.Jobs, sender
			d.IDX = &backend.IdentityX{Client: people, Auth: httpserver.Authenticators{JWT: actor, APIKey: actor}.Primitives()}
			return backend.NoClose, nil
		}}},
		Build: app.Build(cfg),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = closeAll(context.Background()) })
	w.Handler = handler
	self.Config.Handler = handler
	self.Start()
	t.Cleanup(self.Close)
	return w
}

// actor signs in whoever the credential names: in these tests a token is just
// the actor's ID, after "overdue:" for someone who missed a legal deadline.
func actor(ctx context.Context, token string) (context.Context, error) {
	raw, overdue := strings.CutPrefix(token, "overdue:")
	id, err := uuid.Parse(raw)
	if err != nil {
		return ctx, &idx.InvalidTokenError{Cause: err}
	}
	caller := &idx.Identity{Sub: idx.Subject{ID: id, Type: idx.HumanActorType}, Cred: idx.Credential{Type: idx.TokenCredentialType}}
	if overdue {
		caller.LegalAcceptanceDue = new(time.Now().Add(-time.Minute))
	}
	return idx.WithIdentity(ctx, caller), nil
}

type Answer struct {
	T      *testing.T
	Status int
	Body   []byte
	Header http.Header
}

// Call sends a request as the wallet's owner.
func (w *API) Call(method, path string, body any) Answer {
	w.T.Helper()
	return w.CallAs(w.Owner.String(), method, path, body)
}

func (w *API) CallAs(token, method, path string, body any) Answer {
	w.T.Helper()
	return w.Send(method, path, body, http.Header{"Authorization": {"Bearer " + token}})
}

func (w *API) Send(method, path string, body any, header http.Header) Answer {
	w.T.Helper()
	raw, ok := body.([]byte)
	if !ok && body != nil {
		var err error
		raw, err = json.Marshal(body)
		if err != nil {
			w.T.Fatal(err)
		}
	}
	req := httptest.NewRequestWithContext(w.T.Context(), method, path, bytes.NewReader(raw))
	req.Header = header.Clone()
	if req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	w.Handler.ServeHTTP(rec, req)
	return Answer{T: w.T, Status: rec.Code, Body: rec.Body.Bytes(), Header: rec.Header()}
}

// Into checks the status and reads the body.
func (a Answer) Into(status int, v any) {
	a.T.Helper()
	a.Is(status)
	err := json.Unmarshal(a.Body, v)
	if err != nil {
		a.T.Fatalf("%v: %s", err, a.Body)
	}
}

func (a Answer) Is(status int) {
	a.T.Helper()
	if a.Status != status {
		a.T.Fatalf("status = %d, want %d: %s", a.Status, status, a.Body)
	}
}

// Problem checks the answer is the problem with this status and slug.
func (a Answer) Problem(status int, slug string) {
	a.T.Helper()
	var p struct{ Type string }
	a.Into(status, &p)
	if got := strings.TrimPrefix(p.Type, "http://payssage.test/problems/"); got != slug {
		a.T.Fatalf("problem = %s, want %s: %s", got, slug, a.Body)
	}
}

type Object = map[string]any

func (w *API) ID(a Answer) string {
	w.T.Helper()
	var out struct{ ID string }
	a.Into(http.StatusCreated, &out)
	return out.ID
}

// Shop is a wallet with a fee of 5%, a connected seller and an app listening
// for webhooks: what most tests start from.
type Shop struct {
	Wallet, Seller string
}

func (w *API) NewShop() Shop {
	w.T.Helper()
	s := Shop{Wallet: w.ID(w.Call("POST", "/wallets", Object{"name": uuid.New().String()}))}
	w.NewCollector(s.Wallet, "client-"+s.Wallet)
	w.Call("PATCH", "/wallets/"+s.Wallet+"/fee", Object{"fee_bps": 500}).Is(http.StatusNoContent)
	// Each shop has its own account.
	w.shops++
	s.Seller = w.Connect(s.Wallet, 9000000001+w.shops)
	w.Listen(s.Wallet)
	return s
}

// NewCollector is a client's own MercadoPago app, set up the way a person
// would: the app at the provider, then the collector, then its webhook address
// back in the app.
func (w *API) NewCollector(wallet, clientID string) (c models.Collector) {
	w.T.Helper()
	app := mercadopago.App{
		ClientID: clientID, ClientSecret: "secret-of-" + clientID, WebhookSecret: "hook-of-" + clientID,
		RedirectURI: "https://payssage.test/callback/mercadopago",
	}
	w.MP.AddApp(app)
	w.Call("POST", "/wallets/"+wallet+"/collectors", Object{
		"provider": "mercadopago", "name": clientID, "client_id": app.ClientID, "client_secret": app.ClientSecret, "webhook_secret": app.WebhookSecret,
	}).Into(http.StatusCreated, &c)
	app.WebhookURL = strings.TrimPrefix(c.WebhookURL, "http://payssage.test")
	w.MP.AddApp(app)
	return c
}

// Listen registers the tenant app's webhook endpoint on a wallet.
func (w *API) Listen(wallet string) {
	w.T.Helper()
	w.Call("POST", "/wallets/"+wallet+"/webhooks/endpoints", Object{"name": "app", "url": w.App.URL}).Is(http.StatusCreated)
}

// Connect takes a seller through the provider's consent and back.
func (w *API) Connect(wallet string, account int64) (sellerID string) {
	w.T.Helper()
	return w.ConnectAs(Shop{Wallet: wallet}, "", account)
}

// ConnectAs connects a seller the wallet already has, or a new one.
func (w *API) ConnectAs(s Shop, seller string, account int64) (sellerID string) {
	w.T.Helper()
	body := Object{"flow": "seller", "wallet_id": s.Wallet, "final_redirect_url": "https://app.test/done"}
	if seller != "" {
		body["seller_id"] = seller
	}
	var consent string
	w.Call("POST", "/providers/mercadopago/connect", body).Into(http.StatusOK, &consent)
	_, state, _ := strings.Cut(consent, "state=")
	var back string
	w.Send("GET", "/providers/mercadopago/callback?code="+w.MP.Approve(account)+"&state="+state, nil, http.Header{}).
		Into(http.StatusOK, &back)
	return w.SellerOf(s.Wallet, strconv.FormatInt(account, 10))
}

// SellerOf is the wallet's seller for a provider account.
func (w *API) SellerOf(wallet, account string) string {
	w.T.Helper()
	for _, seller := range w.Sellers(wallet) {
		if seller.ProviderUserID == account {
			return seller.ID.String()
		}
	}
	w.T.Fatalf("account %s is not a seller", account)
	return ""
}

func (w *API) Sellers(wallet string) []models.Seller {
	w.T.Helper()
	var list struct{ Items []models.Seller }
	w.Call("GET", "/wallets/"+wallet+"/sellers", nil).Into(http.StatusOK, &list)
	return list.Items
}

// Receive delivers the webhooks the fake has sent so far, and runs the jobs
// they queue.
func (w *API) Receive() {
	w.T.Helper()
	w.Mu.Lock()
	hooks := w.Hooks
	w.Hooks = nil
	w.Mu.Unlock()
	for _, h := range hooks {
		w.Send("POST", h.URL, h.Body, h.Header).Is(http.StatusNoContent)
	}
	w.Jobs.Work(w.T)
}

// RunJob runs a job, and those it queues. arg is nil for one that takes nothing.
func (w *API) RunJob(name string, arg any) {
	w.T.Helper()
	err := w.Jobs.Enqueue(w.T.Context(), libjobs.New(name, arg))
	if err != nil {
		w.T.Fatal(err)
	}
	w.Jobs.Work(w.T)
}

// SellerToken is a seller's access token, as the provider knows it.
func (w *API) SellerToken(seller string) string {
	w.T.Helper()
	vault, err := crypto.NewVault(strings.Repeat("ab", 32))
	if err != nil {
		w.T.Fatal(err)
	}
	var stored json.RawMessage
	err = w.Pool.QueryRow(w.T.Context(), `SELECT credentials FROM seller_connections WHERE seller_id = $1 AND NOT sandbox`, seller).Scan(&stored)
	if err != nil {
		w.T.Fatal(err)
	}
	var creds models.MercadoPagoCredentials
	err = vault.Open(stored, &creds)
	if err != nil {
		w.T.Fatal(err)
	}
	return creds.AccessToken
}

func migrations() string {
	_, file, _, _ := runtime.Caller(0) //nolint:dogsled // only the file matters
	return filepath.Join(filepath.Dir(file), "../../../db/migrations")
}
