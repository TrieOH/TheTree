// Package api is for tests only: Payssage as it runs in production, over a
// test's database, with fakes of the providers and an app that uses it. Its
// tests are in the external test package of the feature they are about, because
// it imports every feature.
package api

import (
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
	"uuid"

	"lib/crypto"
	"lib/testing/apitest"
	"lib/testing/mailtest"
	"lib/testing/pgtest"
	"payssage/internal/app"
	"payssage/internal/providers/fakes/mercadopago"
	"payssage/internal/providers/fakes/script"
	"payssage/internal/providers/fakes/stripe"
	"payssage/models"

	"github.com/TrieOH/TheTree/sdk/go/IdentityX/idxtest"
	"github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/backend/jobs"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/jobs/jobstest"
)

// API is a running Payssage, talking HTTP to a fake MercadoPago and to an app
// that receives its webhooks. Only what's outside of it is the test's.
type API struct {
	*idxtest.IdentityX

	T        *testing.T
	Payssage *apitest.App
	DB       *pgtest.Database
	Jobs     *jobstest.Queue
	Mail     *mailtest.Inbox
	MP       *mercadopago.Server
	Stripe   *stripe.Server
	App      *tenantApp
	Owner    *idxtest.Person
	shops    int64

	Mu    sync.Mutex
	Hooks []script.Webhook // sent by the fake, not delivered yet
}

type (
	Object = apitest.Object
	Answer = apitest.Answer
)

func New(t *testing.T, settings ...func(*app.Config)) *API {
	t.Helper()
	people := idxtest.New(t)
	w := &API{
		IdentityX: people, T: t, DB: Postgres(t), Jobs: jobstest.New(), Mail: mailtest.Start(t).Inbox(t),
		Owner: people.Person(), App: newTenantApp(t),
	}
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
	cfg.Postgres, cfg.SMTP = w.DB.Config(), w.Mail.Config()
	login := people.Config()
	cfg.IdentityX = identityx.Config{URL: login.BaseURL, APIKey: login.APIKey, ProjectID: login.ProjectID}
	for _, set := range settings {
		set(&cfg)
	}
	w.Payssage = apitest.Open(t, app.New(cfg, jobs.OnQueue(w.Jobs)))
	self.Config.Handler = w.Payssage.Handler
	self.Start()
	t.Cleanup(self.Close)
	return w
}

// Call sends a request as the wallet's owner.
func (w *API) Call(method, path string, body any) Answer {
	w.T.Helper()
	return w.CallAs(w.Owner, method, path, body)
}

func (w *API) CallAs(who *idxtest.Person, method, path string, body any) Answer {
	w.T.Helper()
	return w.Payssage.As(who.Token()).Call(method, path, body)
}

// Send sends a request with headers of its own.
func (w *API) Send(method, path string, body any, header http.Header) Answer {
	w.T.Helper()
	client := w.Payssage.Client
	for name := range header {
		client = client.With(name, header.Get(name))
	}
	return client.Call(method, path, body)
}

// Shop is a wallet with a fee of 5%, a connected seller and an app listening
// for webhooks: what most tests start from.
type Shop struct {
	Wallet, Seller string
}

func (w *API) NewShop() Shop {
	w.T.Helper()
	s := Shop{Wallet: w.Call("POST", "/wallets", Object{"name": uuid.New().String()}).ID()}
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
	err = w.DB.Pool.QueryRow(w.T.Context(), `SELECT credentials FROM seller_connections WHERE seller_id = $1 AND NOT sandbox`, seller).Scan(&stored)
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

// Postgres is a migrated database, only for the test.
func Postgres(tb testing.TB) *pgtest.Database {
	tb.Helper()
	_, file, _, _ := runtime.Caller(0) //nolint:dogsled // only the file matters
	return pgtest.Start(tb).Migrated(tb, filepath.Join(filepath.Dir(file), "../../../db/migrations"))
}
